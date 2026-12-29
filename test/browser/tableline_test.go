//go:build browser

package browser

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// TestTheLineUnderARowGoesOnUnderItsPinnedActions holds the line under a table's
// row to the whole of the row. It was one the table drew for all its cells
// together, which lies beneath the ground a pinned cell stands on: wherever a
// table scrolled sideways, the lines stopped before the actions. A long table's
// headings keep theirs as its rows pass beneath them, where such a line went
// along with the first row.
//
// Read off a picture of the page, because what covers a line is in no style.
func TestTheLineUnderARowGoesOnUnderItsPinnedActions(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for i := 1; i <= 14; i++ {
		organisation := fmt.Sprintf(`JSON.stringify({ name: 'Organisation %02d %s', number: '%02d%s' })`,
			i, strings.Repeat("unbroken", 4), i, strings.Repeat("unbroken", 3))

		if status := p.askThePage("POST", "/organisations", organisation); status != "201" {
			t.Fatalf("creating organisation %d answered %s", i, status)
		}
	}

	p.run("open the organisations", chromedp.EmulateViewport(640, 700),
		chromedp.Evaluate(`switchView('customers'); refreshAll()`, nil))
	p.waitForRows("#table-organisation tbody tr", 14)
	p.waitEvaluates("whether the table scrolls",
		`String(document.querySelector('#table-organisation').classList.contains('claiming'))`, "true")
	p.run("scroll into it, no notice over it and no pointer", chromedp.MouseEvent(input.MouseMoved, 1, 1), chromedp.Evaluate(`(() => {
		document.querySelector('#toast').replaceChildren();
		const box = document.querySelector('.table-wrap:has(> #table-organisation)');
		box.scrollIntoView({ block: 'center' });
		box.scrollTop = 100;
	})()`, nil))
	p.settled()

	type edge struct{ Left, Bottom int }

	var rows []struct {
		Said          string
		First, Pinned edge
	}

	// Every row whose two ends are in sight with what follows them: under the
	// headings, over the shade at the box's foot that says there is more, and over
	// the dock, which takes no press while it is faded and is back by the time the
	// picture is taken. The last one has no line.
	p.evalJSON(`JSON.stringify([...document.querySelector('#table-organisation').rows].slice(0, -1).map((row) => {
		const foot = Math.min(document.querySelector('#dock').getBoundingClientRect().top,
			row.closest('.table-wrap').getBoundingClientRect().bottom - 40);
		const ends = [row.cells[0], row.querySelector('.actions')];
		const at = ends.map((cell) => cell.getBoundingClientRect());
		const under = ({ left, bottom }, down) => document.elementFromPoint(left + 3, bottom + down);
		const seen = ends.every((cell, i) => at[i].bottom + 4 < foot && cell.contains(under(at[i], -4)) && under(at[i], 4)?.closest('tr'));
		const [First, Pinned] = at.map(({ left, bottom }) => ({ Left: Math.round(left), Bottom: Math.round(bottom) }));
		return seen && { Said: row.cells[1].textContent.slice(0, 15), First, Pinned };
	}).filter(Boolean))`, &rows)

	if len(rows) < 4 {
		t.Fatalf("%d rows of the table are in sight, too few to tell anything by", len(rows))
	}

	var shot []byte

	p.run("take a picture", chromedp.CaptureScreenshot(&shot))

	picture, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		t.Fatalf("reading the picture of the page: %v", err)
	}

	for _, row := range rows {
		first := lineNear(picture, row.First.Left+3, row.First.Bottom)
		pinned := lineNear(picture, row.Pinned.Left+3, row.Pinned.Bottom)

		if first == 0 || pinned != first {
			t.Errorf("the line under %q is drawn %d pixels down the page under its first cell and %d under its actions, "+
				"with 0 for no line; want one line", row.Said, first, pinned)
		}
	}

	if t.Failed() {
		p.saveShot(t, "table-lines.png")
	}
}

// lineNear answers how far down a picture a line is drawn at a cell's lower edge,
// in the column of pixels x, or 0 where there is none: the first row of pixels
// about the edge that stands out from the cell above it.
func lineNear(picture image.Image, x, edge int) int {
	ground := picture.At(x, edge-6)

	for y := edge - 2; y <= edge+1; y++ {
		if apart(picture.At(x, y), ground) > 36 {
			return y
		}
	}

	return 0
}

// apart is how much two colours differ, their three parts taken together: a
// table's line and its card differ by about sixty in either theme.
func apart(a, b color.Color) int {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()

	sum := 0

	for _, pair := range [][2]uint32{{ar, br}, {ag, bg}, {ab, bb}} {
		one, other := int(pair[0]>>8), int(pair[1]>>8)
		sum += max(one-other, other-one)
	}

	return sum
}
