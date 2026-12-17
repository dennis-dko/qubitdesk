//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// TestTheCardsGrowWithAWideScreen holds the column the cards stand in to the
// window it is shown in.
//
// It was 1,080 pixels at every width, which on a laptop is most of the window
// and on the maintainer's screen - 2,576 pixels across - was 42 per cent of it:
// cards in a narrow strip down the middle of an empty backdrop. He asked on
// 2026-11-30 for the cards to be larger where the screen is. So the column
// grows with the window past a desktop's width, to 56 per cent of it and no
// more than 1,440 pixels - the backdrop's pulse and clock stand beside it - and
// stays as it was up to there: the screens, the tabs and the pictures in the
// README were all laid out at a laptop's width, and none of them changes.
func TestTheCardsGrowWithAWideScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	for _, size := range []struct {
		w, h     int64
		min, max float64
	}{
		{1280, 900, 1080, 1080},
		{1920, 1080, 1080, 1080},
		{2200, 1200, 1225, 1240},
		{2576, 975, 1440, 1440},
		{3440, 1440, 1440, 1440},
	} {
		at := fmt.Sprintf("%dx%d", size.w, size.h)

		p.run("a window of "+at, chromedp.EmulateViewport(size.w, size.h))

		var column float64

		p.evalJSON(`JSON.stringify(document.querySelector('main').getBoundingClientRect().width)`, &column)

		if column < size.min-1 || column > size.max+1 {
			t.Errorf("at %s the cards stand in a column %.0fpx wide, want %.0f to %.0f", at, column, size.min, size.max)
		}
	}
}
