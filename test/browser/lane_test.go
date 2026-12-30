//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// The column a list is picked beside is put away with one press and brought back with the next,
// and the list has the room it leaves. It stays as the account left it, after a reload and on
// every later visit - each list's by itself, and not for the next account in the same browser.
// Where the column stands over the list it folds to its heading instead, and is there again.
func TestTheColumnBesideAListStaysAwayOnceItIsPutAway(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// columns says of every list what the button before its search does, and whether the
	// column is away.
	const columns = `['tickets', 'assets', 'faq', 'changes'].map((place) => {
		const at = (part) => document.querySelector('#view-' + place + ' ' + part);
		const turn = at('.lane-turn');
		if (!turn) return place + ': no button';

		const away = at('.lane-side').hidden;
		if ((turn.getAttribute('aria-expanded') === 'false') !== away) return place + ' says it is there and is not, or the other way round';
		if (turn.title !== turn.getAttribute('aria-label')) return place + ' is called two things';

		return place + ': ' + (turn.hidden ? 'no button' : turn.title) + (away ? ', away' : '');
	}).join(' | ')`

	const (
		there = "tickets: Hide column | assets: Hide column | faq: Hide column | changes: Hide column"
		away  = "tickets: Show column, away | assets: Show column, away | faq: Show column, away | changes: Show column, away"
		room  = `(() => {
			const [lanes, list] = ['.lanes', '.lane-main'].map((part) => document.querySelector('.view:not([hidden]) ' + part).getBoundingClientRect());

			return list.left === lanes.left && list.right === lanes.right ? 'the whole window' : 'beside the column';
		})()`
	)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the columns to begin with", columns, there)

	for _, list := range []struct{ place, put string }{
		{"tickets", "tickets: Show column, away | assets: Hide column | faq: Hide column | changes: Hide column"},
		{"assets", "tickets: Show column, away | assets: Show column, away | faq: Hide column | changes: Hide column"},
		{"faq", "tickets: Show column, away | assets: Show column, away | faq: Show column, away | changes: Hide column"},
		{"changes", away},
	} {
		turn := "#view-" + list.place + " .lane-turn"

		p.run("open the "+list.place, p.openScreen(list.place))
		p.waitEvaluates("the room of the "+list.place, room, "beside the column")

		if where := p.focusAfterPressing(turn); where != turn {
			t.Errorf("once the column beside the %s is put away the focus is on %s", list.place, where)
		}

		p.waitEvaluates("the column beside the "+list.place+" put away", columns, list.put)
		p.waitEvaluates("the room of the "+list.place+" without it", room, "the whole window")
	}

	p.reload()
	p.waitEvaluates("the columns after a reload", columns, away)

	p.run("a window with no room beside a list", chromedp.EmulateViewport(980, 900))
	p.waitEvaluates("the columns over the lists", columns, "tickets: no button | assets: no button | faq: no button | changes: no button")
	p.waitEvaluates("folded to their headings",
		`[...document.querySelectorAll('#view-faq .lane-side > details')].map((card) => card.open).join()`, "false")
	p.run("a wide one again", chromedp.EmulateViewport(1280, 900))
	p.waitEvaluates("the columns beside the lists again", columns, away)

	p.chooseLanguage("de")
	p.waitEvaluates("the buttons in German", `[...document.querySelectorAll('.lane-turn')].map((turn) => turn.title).join(' | ')`,
		"Spalte einblenden | Spalte einblenden | Spalte einblenden | Spalte einblenden")
	p.chooseLanguage("en")

	p.run("open the tickets", p.openScreen("tickets"))
	p.run("bring their column back", p.click("#view-tickets .lane-turn"))
	p.waitEvaluates("one column back", columns, "tickets: Hide column | assets: Show column, away | faq: Show column, away | changes: Show column, away")

	p.becomeWorker()
	p.waitEvaluates("the columns of the next account", columns, there)
}
