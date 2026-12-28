//go:build browser

package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// backdropSeen is what a screen's backdrop shows: which theme's drawing is in
// view, and where its clock and its pulse stand.
type backdropSeen struct {
	Dark    bool               `json:"dark"`
	Light   bool               `json:"light"`
	Symbols map[string]rectBox `json:"symbols"`
	Width   float64            `json:"width"`
	Height  float64            `json:"height"`
}

type rectBox struct {
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
}

// readBackdrop answers, once the window has been drawn at its present shape,
// what the svg a selector names shows.
func readBackdrop(selector string) string {
	return `(async () => {
		await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));

		const svg = document.querySelector('` + selector + `');
		const shown = (group) => getComputedStyle(group).display !== 'none';
		const dark = svg.querySelector('.backdrop-dark');
		const light = svg.querySelector('.backdrop-light');
		const drawn = shown(dark) ? dark : light;
		const box = (part) => {
			const r = drawn.querySelector(part).getBoundingClientRect();

			return { left: r.left, right: r.right, top: r.top, bottom: r.bottom };
		};

		return JSON.stringify({
			dark: shown(dark),
			light: shown(light),
			symbols: { clock: box('.backdrop-clock'), pulse: box('.backdrop-pulse') },
			width: window.innerWidth,
			height: window.innerHeight,
		});
	})()`
}

// checkBackdrop holds what a backdrop shows to the theme in force and to the
// window: both symbols whole inside it.
func checkBackdrop(t *testing.T, where, theme string, seen backdropSeen) {
	t.Helper()

	if seen.Dark != (theme == "dark") || seen.Light != (theme == "light") {
		t.Errorf("%s, %s theme: the dark drawing is shown: %v, the light one: %v", where, theme, seen.Dark, seen.Light)
	}

	if len(seen.Symbols) != 2 {
		t.Fatalf("%s: found %d of the clock and the pulse", where, len(seen.Symbols))
	}

	for name, box := range seen.Symbols {
		if box.Left < -1 || box.Top < -1 || box.Right > seen.Width+1 || box.Bottom > seen.Height+1 {
			t.Errorf("%s, %s theme: the %s runs from %.0f,%.0f to %.0f,%.0f, past the edge of a %.0fx%.0f window",
				where, theme, name, box.Left, box.Top, box.Right, box.Bottom, seen.Width, seen.Height)
		}
	}
}

// TestTheSignInBackdropShowsTheClockAndThePulseWhole opens the sign-in screen
// at a desktop's size and a telephone's, in both themes, and finds the backdrop
// the maintainer chose on 2026-11-27 for every screen somebody signs in, sets
// up or connects on: drawn behind the card, in the theme in force, with the
// clock and the pulse whole inside the window and neither of them hidden behind
// the card - beside it on a wide screen, above and below it on an upright one.
func TestTheSignInBackdropShowsTheClockAndThePulseWhole(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.waitShown("#form-login")

	for _, size := range []struct {
		name string
		w, h int64
	}{{"a desktop", 1600, 900}, {"a telephone", 390, 844}} {
		for _, theme := range []string{"dark", "light"} {
			p.run(size.name, chromedp.EmulateViewport(size.w, size.h))
			p.run(theme, chromedp.Evaluate(`document.documentElement.dataset.theme = '`+theme+`'`, nil))

			var seen backdropSeen

			var raw string

			p.awaitJSON(readBackdrop("#login-backdrop"), &raw)

			if err := json.Unmarshal([]byte(raw), &seen); err != nil {
				t.Fatalf("reading the backdrop answered %q: %v", raw, err)
			}

			checkBackdrop(t, size.name, theme, seen)

			var card rectBox

			p.evalJSON(`JSON.stringify((() => {
				const r = document.querySelector('.login-card').getBoundingClientRect();

				return { left: r.left, right: r.right, top: r.top, bottom: r.bottom };
			})())`, &card)

			for name, box := range seen.Symbols {
				x, y := (box.Left+box.Right)/2, (box.Top+box.Bottom)/2

				if x > card.Left && x < card.Right && y > card.Top && y < card.Bottom {
					t.Errorf("%s, %s theme: the %s stands behind the card, where nobody sees it", size.name, theme, name)
				}
			}
		}
	}

	// Behind the card rather than over it. The backdrop takes no pointer, so the
	// browser's own answer to "what is here" passes over it; it is asked with the
	// backdrop taking one for the moment.
	var behind struct {
		Card     bool `json:"card"`
		Backdrop bool `json:"backdrop"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const backdrop = document.querySelector('#login-backdrop');
		backdrop.style.pointerEvents = 'auto';
		const card = document.querySelector('#form-login').getBoundingClientRect();
		const middle = document.elementFromPoint(card.left + card.width / 2, card.top + card.height / 2);
		const corner = document.elementFromPoint(4, 4);
		backdrop.style.pointerEvents = '';
		return { card: Boolean(middle?.closest('#form-login')), backdrop: Boolean(corner?.closest('#login-backdrop')) };
	})())`, &behind)

	if !behind.Card || !behind.Backdrop {
		t.Errorf("the backdrop is not behind the card: the card is on top in its middle: %v, the backdrop in a corner: %v",
			behind.Card, behind.Backdrop)
	}
}

// TestTheInstallerDrawsTheSameBackdrop opens the installer, which a new
// installation shows before it has a database, and finds the backdrop there:
// the first screen of an installation is drawn as the screens that follow it.
func TestTheInstallerDrawsTheSameBackdrop(t *testing.T) {
	t.Parallel()

	app := harness.StartUnconfigured(t)

	ctx, done := installerInGerman(t, app)
	defer done()

	var raw string

	if err := chromedp.Run(ctx, chromedp.Evaluate(readBackdrop("#install-backdrop"), &raw, awaitPromise)); err != nil {
		t.Fatalf("reading the installer's backdrop: %v", err)
	}

	var seen backdropSeen

	if err := json.Unmarshal([]byte(raw), &seen); err != nil {
		t.Fatalf("reading the installer's backdrop answered %q: %v", raw, err)
	}

	theme := "light"
	if seen.Dark {
		theme = "dark"
	}

	checkBackdrop(t, "the installer", theme, seen)
}

// TestEveryPageStandsOnTheQuietBackdrop signs in and finds the backdrop behind
// the pages: the whole window, under the cards, and drawn without the blur
// filters of the sign-in screen's, which a screen would otherwise keep painting
// under everything on it.
func TestEveryPageStandsOnTheQuietBackdrop(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a desktop", chromedp.EmulateViewport(1440, 900))

	var page struct {
		Calm     bool    `json:"calm"`
		Width    float64 `json:"width"`
		Height   float64 `json:"height"`
		Window   float64 `json:"window"`
		Tall     float64 `json:"tall"`
		Drawn    bool    `json:"drawn"`
		Filters  int     `json:"filters"`
		Margin   string  `json:"margin"`
		CardOver bool    `json:"cardOver"`
	}

	p.awaitJSON(`(async () => {
		await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));

		const backdrop = document.querySelector('#page-backdrop');
		const box = backdrop.getBoundingClientRect();
		const card = document.querySelector('main .card:not([hidden])').getBoundingClientRect();

		// Halfway down the page's left edge: between the places and the cards, under
		// the bar and above the footer. Under the page's own boxes rather than over
		// them is where a backdrop of z-index -1 stands, so the question is not what
		// is on top there but whether anything above the backdrop paints over it.
		// The body's colour is not its own box's: with none on the root it is the
		// canvas's, which lies under everything.
		const edge = document.querySelector('.frame-page').getBoundingClientRect().left;
		backdrop.style.pointerEvents = 'auto';
		const stack = document.elementsFromPoint(edge + 8, window.innerHeight / 2);
		const middle = document.elementFromPoint(card.left + card.width / 2, card.top + card.height / 2);
		backdrop.style.pointerEvents = '';

		const rootPaints = getComputedStyle(document.documentElement).backgroundColor !== 'rgba(0, 0, 0, 0)';
		const paints = (el) => {
			if (el === document.documentElement || (el === document.body && !rootPaints)) return false;

			const style = getComputedStyle(el);

			return style.backgroundColor !== 'rgba(0, 0, 0, 0)' || style.backgroundImage !== 'none';
		};
		const at = stack.findIndex((el) => el.closest('#page-backdrop'));
		const margin = at < 0 ? 'nothing of the backdrop' : stack.slice(0, at).filter(paints)
			.map((el) => el.tagName.toLowerCase() + (el.id ? '#' + el.id : '')).join(', ');

		return {
			calm: backdrop.classList.contains('calm'),
			width: box.width,
			height: box.height,
			window: window.innerWidth,
			tall: window.innerHeight,
			drawn: backdrop.querySelector('.backdrop-clock') !== null,
			filters: backdrop.querySelectorAll('[filter]').length,
			margin,
			cardOver: Boolean(middle && !middle.closest('#page-backdrop')),
		};
	})()`, &page)

	if !page.Calm || !page.Drawn {
		t.Fatalf("the page's backdrop is quiet: %v, drawn: %v", page.Calm, page.Drawn)
	}

	if page.Width < page.Window-1 || page.Height < page.Tall-1 {
		t.Errorf("the page's backdrop is %.0fx%.0f in a %.0fx%.0f window", page.Width, page.Height, page.Window, page.Tall)
	}

	if page.Filters != 0 {
		t.Errorf("the page's backdrop paints %d blurred parts under every page", page.Filters)
	}

	if page.Margin != "" {
		t.Errorf("the page's backdrop does not show beside the cards: %s paints over it", page.Margin)
	}

	if !page.CardOver {
		t.Error("the page's backdrop is drawn over the cards rather than under them")
	}
}

// zoneAt names a time zone whose clock reads hour at the moment now, so that a
// case can open a page in the evening or by day whatever the time is where it
// runs.
func zoneAt(now time.Time, hour int) string {
	offset := ((hour-now.UTC().Hour())%24 + 24) % 24
	if offset > 12 {
		offset -= 24
	}

	switch {
	case offset == 0:
		return "Etc/GMT"
	case offset > 0:
		return fmt.Sprintf("Etc/GMT-%d", offset)
	default:
		return fmt.Sprintf("Etc/GMT+%d", -offset)
	}
}

// The installer is light by day and dark in the evening, by the clock of
// whoever is setting up, as the application's automatic appearance is.
//
// Asked for by the maintainer on 2026-12-01, for the installer and the Android
// app alike, and with nothing to set: the installer followed the system's dark
// mode, so it could disagree with the application it was about to become.
func TestTheInstallerTurnsDarkByTheClock(t *testing.T) {
	t.Parallel()

	app := harness.StartUnconfigured(t)
	now := time.Now()

	for _, at := range []struct {
		hour  int
		theme string
	}{{14, "light"}, {22, "dark"}} {
		alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), launch(t, "de-DE")...)
		ctx, cancel := chromedp.NewContext(alloc)
		ctx, cancelTimeout := context.WithTimeout(ctx, 90*time.Second)

		var theme string

		err := chromedp.Run(ctx,
			emulation.SetTimezoneOverride(zoneAt(now, at.hour)),
			chromedp.Navigate(app.BaseURL()),
			chromedp.WaitVisible("#heading", chromedp.ByID),
			chromedp.Evaluate(`document.documentElement.dataset.theme ?? ''`, &theme))

		cancelTimeout()
		cancel()
		cancelAlloc()

		if err != nil {
			t.Fatalf("opening the installer at %d o'clock: %v", at.hour, err)
		}

		if theme != at.theme {
			t.Errorf("at %d o'clock the installer is %q, want %q", at.hour, theme, at.theme)
		}
	}
}
