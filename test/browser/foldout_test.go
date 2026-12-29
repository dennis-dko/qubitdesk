//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// What folds out under a line is read from its start where there is no room for all of it, and
// its line stays in sight over it, with the arrow that folds it away again: under the head of
// the record where the page scrolls, and under the headings as well in a list long enough to
// scroll in a box of its own.
func TestALineStaysInSightAboveWhatFoldsOutUnderIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + changeTheVendor + `
		for (const versions of [3, 12]) {
			const laptop = await makeAnItem('computer', 'Laptop of ' + versions + ' versions', (data) => {
				data.SectionGeneral[0].sub.Description = [{ value: 'It stands by the window.\n'.repeat(60) }];
			});
			for (let i = 1; i < versions; i += 1) await changeTheVendor(laptop.id, 'Vendor ' + i);
		}`)
	p.run("a window with the height for a head that stays", chromedp.EmulateViewport(1280, 800))

	for _, c := range []struct {
		list           string
		asset, version int
	}{
		{"a short list", 1, 2},
		{"a list in a box of its own", 2, 8},
	} {
		p.goToAddress(fmt.Sprintf("assets/%d", c.asset))
		p.waitForText("#asset-heading", fmt.Sprintf("A#%08d", c.asset))

		// Pressed from a script, because click brings what it presses into sight first.
		p.run("press an arrow in the middle of the window", chromedp.Evaluate(fmt.Sprintf(`(() => {
			const arrow = document.querySelector('#table-asset-versions [data-fold-out="%d"]');
			arrow.closest('tr').scrollIntoView({ block: 'center' });
			arrow.click();
		})()`, c.version), nil))
		p.waitEvaluates("the line in "+c.list, fmt.Sprintf(`(() => {
			const sheet = document.querySelector('#table-asset-versions-%d');
			if (!sheet) return 'not yet';

			const { top, bottom } = sheet.previousElementSibling.getBoundingClientRect();
			const over = Math.max(...['#asset-detail', '#table-asset-versions th'].map((lies) => document.querySelector(lies).getBoundingClientRect().bottom));

			return top < over - 1 || bottom > innerHeight ? 'gone' : top > over + 10 ? 'in sight, with room above it' : 'in sight';
		})()`, c.version), "in sight")
	}
}
