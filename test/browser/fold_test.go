//go:build browser

package browser

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// TestEveryFoldLooksAlike holds every fold, a summary that opens what it heads,
// to one look: the muted colour with a pointer, bold, at the size of the text
// around it. There are five: a ticket's history, a chart's figures as a table,
// what each right allows, the two-factor key to type in by hand and the technical
// details under a refusal. In the time recording this was cloned from they came in
// three sizes, two colours and two weights, and so read as different kinds of
// thing. A card that folds to its heading is no such line: its summary is the
// card's heading, and looks as one.
func TestEveryFoldLooksAlike(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var looks struct {
		Folds map[string]map[string]string `json:"folds"`
		Text  string                       `json:"text"`
		Muted string                       `json:"muted"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const look = (summary) => {
			const style = getComputedStyle(summary);

			return { color: style.color, cursor: style.cursor, fontSize: style.fontSize, fontWeight: style.fontWeight };
		};
		// The technical details are made when a refusal carries some, so one is
		// made here, in a card as a refusal under a form would stand, and taken
		// away again.
		const refusal = detailDisclosure('connection refused');
		document.querySelector('#form-role').append(refusal);

		const folds = {
			'a ticket\'s history': look(document.querySelector('#ticket-history > summary')),
			'a chart as a table': look(document.querySelector('.overview-table > summary')),
			'the rights legend': look(document.querySelector('#permission-legend > summary')),
			'the two-factor key': look(document.querySelector('#totp-manual > summary')),
			'a refusal\'s details': look(refusal.querySelector(':scope > summary')),
		};

		refusal.remove();

		// The colour a hint is written in, from a hint made for the purpose.
		const hint = document.createElement('p');
		hint.className = 'muted';
		document.querySelector('#form-role').append(hint);
		const muted = getComputedStyle(hint).color;
		hint.remove();

		return { folds, text: getComputedStyle(document.body).fontSize, muted };
	})())`, &looks)

	if len(looks.Folds) != 5 {
		t.Fatalf("measured %d folds, want the five this was written for", len(looks.Folds))
	}

	for name, look := range looks.Folds {
		if weight, err := strconv.Atoi(look["fontWeight"]); err != nil || weight < 600 {
			t.Errorf("%s is folded under a summary of weight %q, want bold", name, look["fontWeight"])
		}

		if look["fontSize"] != looks.Text {
			t.Errorf("%s is folded under a summary of %s, want the %s of the text around it", name, look["fontSize"], looks.Text)
		}

		if look["color"] != looks.Muted || look["cursor"] != "pointer" {
			t.Errorf("%s is folded under a summary in %s with a %s cursor, want the muted %s and a pointer",
				name, look["color"], look["cursor"], looks.Muted)
		}
	}
}

// measureFoldSpace answers with every fold on the open screen that stands
// further from or nearer to what is around it than the fold space: the element
// above it, the element below it, and, opened, what it unfolds under its line.
// A fold at the foot of its container has the container's padding under it
// rather than the space. A fold is opened to measure what it unfolds, closed to
// measure what stands under it - an open one is followed by what it unfolded -
// and left as it was found. A card that folds to its heading stands the space of
// the cards from its neighbours and is passed over.
//
// Measured from the words of its line rather than from its box, because the
// words are what somebody sees: room added round them for a finger is not space
// anybody reads, and it put the fold 12 pixels further from what it followed on
// a telephone than on a wide screen while this measured the same box on both.
// And past an element with nothing in it, which takes room nobody can see: in
// the time recording this was cloned from, the one-line booking's preview kept a
// line free while empty, and its fold stood 44 pixels under the button the eye
// measures from.
const measureFoldSpace = `JSON.stringify((() => {
	const space = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--fold-space'));
	// Without it every comparison below is with NaN, which is false, so a page
	// with no token at all would pass.
	if (!Number.isFinite(space)) return ['the stylesheet declares no --fold-space to measure against'];

	const seen = (el) => {
		const box = el.getBoundingClientRect();

		return el.offsetParent !== null && getComputedStyle(el).visibility !== 'hidden' && box.width > 0 && box.height > 0
			&& (el.textContent.trim() !== '' || el.querySelector('*') !== null);
	};

	// The box of the line's words: the summary's own, less any padding round them.
	const words = (summary) => {
		const box = summary.getBoundingClientRect();
		const style = getComputedStyle(summary);

		return {
			top: box.top + parseFloat(style.paddingTop) + parseFloat(style.borderTopWidth),
			bottom: box.bottom - parseFloat(style.paddingBottom) - parseFloat(style.borderBottomWidth),
		};
	};
	const named = (el) => el.id || el.className || el.tagName;
	const problems = [];

	for (const fold of document.querySelectorAll('.view:not([hidden]) details, #login-screen:not([hidden]) details')) {
		if (!seen(fold) || fold.classList.contains('card')) continue;

		const wasOpen = fold.open;
		fold.open = true;

		const summary = fold.querySelector(':scope > summary');
		const line = summary ? words(summary) : fold.getBoundingClientRect();

		let above = fold.previousElementSibling;
		while (above && !seen(above)) above = above.previousElementSibling;

		if (above && Math.abs(line.top - above.getBoundingClientRect().bottom - space) > 1) {
			problems.push(named(fold) + ': ' + Math.round(line.top - above.getBoundingClientRect().bottom) + 'px below ' + named(above));
		}

		let first = summary?.nextElementSibling;
		while (first && !seen(first)) first = first.nextElementSibling;

		if (summary && first && Math.abs(first.getBoundingClientRect().top - line.bottom - space) > 1) {
			problems.push(named(fold) + ': what it unfolds starts '
				+ Math.round(first.getBoundingClientRect().top - line.bottom) + 'px under its line');
		}

		fold.open = false;

		const closed = summary ? words(summary) : fold.getBoundingClientRect();

		let below = fold.nextElementSibling;
		while (below && !seen(below)) below = below.nextElementSibling;

		if (below && Math.abs(below.getBoundingClientRect().top - closed.bottom - space) > 1) {
			problems.push(named(fold) + ': ' + Math.round(below.getBoundingClientRect().top - closed.bottom) + 'px above ' + named(below));
		}

		fold.open = wasOpen;
	}

	return problems;
})())`

// TestEveryFoldStandsTheFoldSpaceFromItsNeighbours measures the space round
// every fold on every screen walkEveryScreen opens, and between a fold's line
// and what it unfolds.
//
// Asked for by the maintainer on 2026-11-27: a fold the same distance from
// everything around it, which was the button space. Measured before that,
// folds stood 12 or 14 pixels under what they followed, and what they unfolded
// 6 or 10 pixels under their line. On 2026-11-30 he asked for a little less,
// and for the same at every width; see
// TestTheFoldsStandTheSameSpaceAtEveryWidth.
func TestEveryFoldStandsTheFoldSpaceFromItsNeighbours(t *testing.T) {
	t.Parallel()

	walkEveryScreen(t, (*page).checkFolds)
}

// TestTheFoldsStandTheSameSpaceAtEveryWidth measures a ticket's history and what
// each right allows on a laptop, on the maintainer's own wide screen and on a
// telephone.
//
// He asked on 2026-11-30, in the time recording this was cloned from, naming its
// one-line booking's fold and the rights legend. Measured there before the
// change: the booking's fold stood 44 pixels under its button on the first two
// and 56 on the telephone, what each right allows 12 and 24. The telephone's 12
// more were the room a finger needs, added round the line as padding.
func TestTheFoldsStandTheSameSpaceAtEveryWidth(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });`)

	for _, size := range []struct {
		w, h  int64
		touch bool
	}{{1280, 900, false}, {2576, 975, false}, {390, 844, true}} {
		at := fmt.Sprintf("%dx%d", size.w, size.h)

		var how []chromedp.EmulateViewportOption
		if size.touch {
			how = append(how, chromedp.EmulateMobile, chromedp.EmulateTouch)
		}

		p.run("a window of "+at, chromedp.EmulateViewport(size.w, size.h, how...))

		p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
		p.openTicketTitled("Printer jams")
		p.waitShown("#ticket-history")
		p.checkFolds(t, "the tickets at "+at)

		// The legend stands in the role's window since 2026-12-01, which is closed
		// again so it does not cover the next width's screens.
		p.run("open the roles", chromedp.Evaluate(`switchView('roles')`, nil))
		p.run("open a new role", p.startCreating("role"))
		p.waitShown("#permission-legend")
		p.checkFolds(t, "the roles at "+at)
		p.run("close it", p.click("#role-reset"))
		p.waitGone("#form-role")
	}
}

// checkFolds reports every fold on the open screen out of the fold space.
func (p *page) checkFolds(t *testing.T, where string) {
	t.Helper()

	var raw string

	p.run("measure the folds of "+where, chromedp.Evaluate(measureFoldSpace, &raw))

	var problems []string

	if err := json.Unmarshal([]byte(raw), &problems); err != nil {
		t.Fatalf("measuring %s answered %q: %v", where, raw, err)
	}

	if len(problems) > 0 {
		t.Errorf("on %s, folds out of the fold space: %s", where, strings.Join(problems, "; "))
	}
}
