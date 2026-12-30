//go:build browser

package browser

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// measureButtonSpace answers with every button on the open screen that stands
// further from or nearer to a neighbour than it should: the button space beside
// it, which app.css declares as --button-space, and a line above it and below
// it, which it declares as --line-space.
//
// Beside a button: the nearest element in the same row of its own container.
// Above it: the nearest element above the row the button stands in - or above
// the button itself where it stands alone in a card, a form or a tile - and
// not one beside it, as a card's title is beside the arrows in its head. A
// button that ends level with a labelled field beside it is measured from the
// top of its row, because what stands above the button there is the field's
// own caption. Below it: the nearest element under that row or button, where
// anything follows it in its container; at the container's foot its padding is
// the space, and the cards' is the same line.
//
// A button at the end of a heading's line, as a list's way to a file is, stands
// across from the heading rather than beside it: it is held to at least the
// space, and what follows the line keeps the heading's own.
//
// Left out, each for its reason: a screen's tabs and the bar's controls, which
// are navigation; a table's buttons, which are a row's; a pager's arrows, a
// chart's legend and the tools over a formatted text, which are one control of
// small parts each; the icons inside fields, on tiles and in toasts; and the
// tour. A link at a tile's foot stands there to line up with the tiles beside
// it, so it is held to at least the space rather than to the space.
const measureButtonSpace = `JSON.stringify((() => {
	const space = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--button-space'));
	const line = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--line-space'));
	// Without them every comparison below is with NaN, which is false, so a page
	// with no token at all would pass.
	if (!Number.isFinite(space)) return ['the stylesheet declares no --button-space to measure against'];
	if (!Number.isFinite(line)) return ['the stylesheet declares no --line-space to measure against'];
	const shown = (el) => el.offsetParent !== null && getComputedStyle(el).visibility !== 'hidden';
	// What a reader sees beside or above a button: not an empty paragraph waiting
	// for a verdict, whose margins collapse through it so it stands flush on what
	// follows, nor a file input kept out of sight at no size.
	const seen = (el) => {
		const box = el.getBoundingClientRect();
		return shown(el) && box.width > 0 && box.height > 0;
	};
	const skip = '.screen-tab, .tab, .topbar *, .nav-toggle, .password-toggle, .date-open, .tile-grip, .tile-hide, '
		+ '.toast-close, .sort-toggle, .pager *, .text-tools *, td *, th *, #tour *, .tour-bubble *, .chart-legend *';
	const holders = '.card, form, .tile, .login-fields';
	const problems = [];

	for (const button of document.querySelectorAll('.view:not([hidden]) button, #login-screen:not([hidden]) button')) {
		if (!shown(button) || button.matches(skip)) continue;

		const name = button.id || button.dataset.i18n || button.textContent.trim().slice(0, 30);
		const box = button.getBoundingClientRect();

		// The element before it in its container, where that stands beside it -
		// each pair of neighbours is measured once, from its right-hand one.
		let before = button.previousElementSibling;
		while (before && !seen(before)) before = before.previousElementSibling;
		if (before) {
			const r = before.getBoundingClientRect();
			const apart = box.left - r.right;
			const acrossFromAHeading = button.matches('.card-head > *') && before.querySelector('h2, h3');
			if (r.bottom > box.top + 1 && r.top < box.bottom - 1 && r.right <= box.left + 1
				&& (acrossFromAHeading ? apart < space - 1 : Math.abs(apart - space) > 1)) {
				problems.push(name + ': ' + Math.round(apart) + 'px beside ' + (before.id || before.className || before.tagName));
			}
		}

		// Above: the row the button stands in, or the button where it stands alone.
		const standing = button.parentElement.matches(holders) ? button : button.parentElement;
		if (!standing.parentElement?.matches(holders)) continue;

		// A button that reads as a link is measured from its edge, as every other
		// button is: it is drawn as a chip since 2026-12-02, and the tint round its
		// words is what a reader sees as its edge.
		const top = standing.getBoundingClientRect().top;
		const bottom = standing.getBoundingClientRect().bottom;
		let above = standing.previousElementSibling;
		while (above && (!seen(above) || above.getBoundingClientRect().bottom > top + 1)) above = above.previousElementSibling;

		if (above) {
			const gap = top - above.getBoundingClientRect().bottom;
			const atATilesFoot = button.closest('.tile') && button === button.parentElement.lastElementChild;

			if (atATilesFoot ? gap < line - 1 : Math.abs(gap - line) > 1) {
				problems.push(name + ': ' + Math.round(gap) + 'px below ' + (above.id || above.className || above.tagName));
			}
		}

		// Below, where something follows: the same line as above, so that a row of
		// buttons with text under it does not sit on that text. Not under a card's
		// head - a heading with a link beside it - which keeps the heading's own
		// space from what follows, as every card's title does.
		const head = standing !== button && (standing.matches('.card-head') || standing.querySelector(':scope > h2, :scope > h3'));
		let below = standing.nextElementSibling;
		while (below && (!seen(below) || below.getBoundingClientRect().top < bottom - 1)) below = below.nextElementSibling;

		if (below && !head && Math.abs(below.getBoundingClientRect().top - bottom - line) > 1) {
			problems.push(name + ': ' + Math.round(below.getBoundingClientRect().top - bottom) + 'px above '
				+ (below.id || below.className || below.tagName));
		}
	}

	return problems;
})())`

// TestEveryButtonStandsTheButtonSpaceFromItsNeighbours measures the space round
// every button on every screen walkEveryScreen opens.
//
// Asked for by the maintainer on 2026-11-25: every button the same distance
// from everything else, left, right, above and below. Measured before the
// change, a row's buttons stood 8, 10 or 12 pixels apart, and a button or a
// row of them 13, 14, 16, 18, 20 or 22 pixels under what it followed - each
// figure the work of whichever rule applied there. One token decided it. On
// 2026-12-01 the maintainer asked for a line above and below instead, the
// distance of the link to the Android app, and nothing measured what stood
// under a button: a row of them stood 8 pixels over the fold under it, or
// none at all. Beside one another they keep the button space.
func TestEveryButtonStandsTheButtonSpaceFromItsNeighbours(t *testing.T) {
	t.Parallel()

	walkEveryScreen(t, (*page).check)
}

// TestALineIsWhereTheAndroidAppsLinkStands holds the line every button and every
// fold keeps from what is around it to the measure the maintainer named on
// 2026-12-01: the link to the Android app, whose words stand that far under the
// sentence above them. Without it the line is a number in the stylesheet that
// nothing ties to what was asked for.
func TestALineIsWhereTheAndroidAppsLinkStands(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a desktop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()
	p.showView("settings")
	p.showTabOf("#install-card")

	var measured struct {
		Words float64 `json:"words"`
		Line  float64 `json:"line"`
		Fold  float64 `json:"fold"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const link = document.querySelector('#install-android-link');
		const above = link.parentElement.previousElementSibling.getBoundingClientRect();
		const root = getComputedStyle(document.documentElement);

		return {
			words: link.getBoundingClientRect().top + parseFloat(getComputedStyle(link).paddingTop) - above.bottom,
			line: parseFloat(root.getPropertyValue('--line-space')),
			fold: parseFloat(root.getPropertyValue('--fold-space')),
		};
	})())`, &measured)

	if !(math.Abs(measured.Words-measured.Line) <= 1) {
		t.Errorf("the link to the Android app stands %.1fpx under the sentence above it, and the line is %.1fpx",
			measured.Words, measured.Line)
	}

	if measured.Fold != measured.Line {
		t.Errorf("a fold keeps %.1fpx from what is around it and a button %.1fpx; both were asked to keep a line",
			measured.Fold, measured.Line)
	}
}

// walkEveryScreen opens every screen of somebody who administers and of an
// agent, every tab of each, and the sign-in screen, at a desktop's width, and has
// check measure each of them.
func walkEveryScreen(t *testing.T, check func(*page, *testing.T, string)) {
	t.Helper()

	for _, who := range []struct {
		name  string
		ready func(*page)
		views []string
	}{
		{"administrator", (*page).readyAdmin, []string{"welcome", "overview", "tickets", "customers", "faq", "users", "roles",
			"ticketsetup", "assets", "communication", "changes", "automation", "assetsetup", "faqsetup", "settings", "admin"}},
		{"agent", (*page).readyWorker, []string{"welcome", "overview", "tickets", "customers", "faq", "assets", "changes", "settings"}},
	} {
		t.Run(who.name, func(t *testing.T) {
			t.Parallel()

			p := open(t)
			p.run("a desktop", chromedp.EmulateViewport(1280, 900))
			p.waitShown("#form-login")
			check(p, t, "the sign-in screen")

			who.ready(p)

			for _, view := range who.views {
				p.run("open "+view, chromedp.Evaluate(`switchView('`+view+`')`, nil))
				p.atRest()

				var tabs []string

				p.run("read its tabs", chromedp.Evaluate(
					`[...document.querySelectorAll('#view-`+view+` .screen-tab')].map((tab) => tab.dataset.cardTab)`, &tabs))

				if len(tabs) == 0 {
					check(p, t, view)

					continue
				}

				for _, tab := range tabs {
					p.run("open "+tab, chromedp.Evaluate(
						`document.querySelector('#view-`+view+` .screen-tab[data-card-tab="`+tab+`"]').click()`, nil))
					p.atRest()
					check(p, t, view+", "+tab)
				}
			}
		})
	}
}

// check reports every button on the open screen out of the button space.
func (p *page) check(t *testing.T, where string) {
	t.Helper()

	var raw string

	p.run("measure the buttons of "+where, chromedp.Evaluate(measureButtonSpace, &raw))

	var problems []string

	if err := json.Unmarshal([]byte(raw), &problems); err != nil {
		t.Fatalf("measuring %s answered %q: %v", where, raw, err)
	}

	if len(problems) > 0 {
		t.Errorf("on %s, out of the button space: %s", where, strings.Join(problems, "; "))
	}
}
