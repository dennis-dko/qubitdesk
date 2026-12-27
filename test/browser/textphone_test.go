//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// On a telephone the tools used less often wait behind a ⋯, and what a tool opens
// stands on the screen whole, as wide as its words are, with entries a finger can
// press - on one held sideways too, where a menu higher than the room there is
// scrolls. The text keeps the focus while a menu is open: with it the keyboard would
// go down, and the text would jump under the finger that is about to choose.
func TestTheEditorIsWorkedOnATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, language := range []string{"en", "de"} {
		p.run("a desktop", chromedp.EmulateViewport(1280, 900))
		p.chooseLanguage(language)

		for _, size := range [][2]int64{{360, 640}, {320, 640}, {640, 320}} {
			width := size[0]
			p.run("a telephone", chromedp.EmulateViewport(width, size[1], chromedp.EmulateMobile, chromedp.EmulateTouch))
			p.openTheEditor()
			p.writeInTheEditor(`<p>a [b]</p>`, "")

			if p.visible(tool("source")) || !p.visible(theEditor+" [data-more]") {
				t.Errorf("at %d the tools used less often do not wait behind the ⋯", width)
			}

			p.run("have the others in sight", p.click(theEditor+" [data-more]"))

			for _, name := range []string{"kind", "tone", "align", "table", "link"} {
				p.run("open "+name, p.click(tool(name)), chromedp.WaitVisible(theEditor+" .text-menu", chromedp.ByQuery))

				for _, problem := range p.menuFaults(theEditor) {
					t.Errorf("in %s at %dpx the menu of %s %s", language, width, name, problem)
				}

				p.run("close "+name, p.click(tool(name)))
				p.waitGone(theEditor + " .text-menu")
			}

			if small := p.tooSmallToPress("body"); len(small) > 0 {
				t.Errorf("in %s at %dpx a finger misses %v", language, width, small)
			}

			p.run("put the others away, and leave the form", p.click(theEditor+" [data-more]"), p.click("#template-cancel"))
			p.waitGone("#form-template")
		}
	}
}

// menuFaults is what is wrong with the menu an editor has open for whoever works it with a
// finger: that it stands off the screen or scrolls sideways, that an entry is too low to be
// pressed, or that it takes the focus from the text where nothing is written in it.
func (p *page) menuFaults(editor string) []string {
	p.t.Helper()

	var found []string

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const found = [];
		const menu = document.querySelector(%q);
		const box = menu.getBoundingClientRect();

		if (box.left < 0 || box.right > innerWidth || box.top < 0 || box.bottom > innerHeight) {
			found.push('stands from ' + [box.left, box.top] + ' to ' + [box.right, box.bottom]);
		}

		if (menu.scrollWidth > menu.clientWidth) found.push('scrolls sideways');

		for (const entry of menu.querySelectorAll('button, input')) {
			const least = entry.matches('.size-cell') ? 32 : 44;
			const { height } = entry.getBoundingClientRect();
			if (height < least) found.push((entry.textContent || entry.className || entry.type) + ' is ' + height + ' high');
		}

		if (!menu.querySelector('input') && !document.activeElement.matches('.text-surface')) found.push('takes the focus from the text');

		return found.slice(0, 3);
	})())`, editor+" .text-menu"), &found)

	return found
}
