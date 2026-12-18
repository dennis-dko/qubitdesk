//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Where an account is kept is written alike for both answers.
//
// "Verzeichnis" was grey where "Lokal" was in the table's ink - a remnant of the
// days it stood as a note beside the buttons - so the maintainer asked on
// 2026-12-03 why the two were formatted differently. They are two answers to one
// question; the directory's explanation is in the cell's tooltip, not its colour.
func TestAnAccountsOriginIsWrittenAlikeWhereverItIsKept(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the accounts", chromedp.Evaluate(`switchView('users')`, nil))

	// One account from the directory beside the local ones, without a directory to
	// bring it: the list is what the page draws, and the page draws what it is given.
	var origins []struct {
		Text   string `json:"text"`
		Colour string `json:"colour"`
		Weight string `json:"weight"`
	}

	p.run("draw a directory account beside the local ones", chromedp.Evaluate(`(() => {
		const ask = api;
		api = async (path, options) => {
			const answer = await ask(path, options);
			if (path === '/users') {
				answer.items.push({ ...answer.items[0], id: 9999, name: 'Lena Test',
					email: 'lena.test@example.com', isExternal: true, isSystem: false });
			}
			return answer;
		};
	})()`, nil),
		chromedp.Evaluate(`loadUsers()`, nil, awaitPromise))

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#table-users tbody tr')].map((row) => {
		const cell = row.cells[3];
		const look = getComputedStyle(cell);
		return { text: cell.textContent.trim(), colour: look.color, weight: look.fontWeight };
	}))`, &origins)

	var local, directory *struct {
		Text   string `json:"text"`
		Colour string `json:"colour"`
		Weight string `json:"weight"`
	}

	for i := range origins {
		switch origins[i].Text {
		case "Local":
			local = &origins[i]
		case "Directory":
			directory = &origins[i]
		}
	}

	if local == nil || directory == nil {
		t.Fatalf("the table does not show both origins: %+v", origins)
	}

	if local.Colour != directory.Colour || local.Weight != directory.Weight {
		t.Errorf("Local is written %s at weight %s and Directory %s at weight %s; want them alike",
			local.Colour, local.Weight, directory.Colour, directory.Weight)
	}
}
