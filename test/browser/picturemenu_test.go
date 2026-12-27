//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// The tool of a picture says whether one is selected, and its menu is about that one alone:
// it goes once the text changes under it, an entry of one that is still open over another
// text does nothing, and none opens for a press that extends what is selected, nor in a
// field nobody can write in.
func TestAPicturesMenuIsAboutThatPicture(t *testing.T) {
	t.Parallel()

	const (
		picture = `<img data-cid="1" alt="x" width="100">`
		opened  = `String(document.querySelectorAll('` + pictureMenu + `:popover-open').length)`
	)

	p := open(t)
	p.openTheTicketWithPictures()

	for _, tc := range []struct{ text, tool string }{
		{`<p>a[` + picture + `]b</p>`, "on, and does something"},
		{`<p>a[` + picture + `b]</p>`, "and does something"},
		{`<pre>a|</pre><p>b</p>`, ""},
	} {
		p.writeIn(anArticle, tc.text)
		p.waitEvaluates("the tool over "+tc.text, `(({ classList, ariaDisabled }) => [classList.contains('on') && 'on', ariaDisabled === 'false' && 'and does something']
			.filter(Boolean).join(', '))(document.querySelector('`+pictureTool+`'))`, tc.tool)
	}

	press := func(what string) {
		t.Helper()
		p.run("press the picture "+what, p.click(anArticle+" img"), chromedp.WaitVisible(pictureMenu, chromedp.ByQuery))
	}

	p.writeIn(anArticle, `<p>a`+picture+`|</p>`)
	p.typeKeys("b")
	press("and take back what was typed")
	p.typeKeys("<Ctrl+z>")
	p.waitGone(pictureMenu)
	p.waitEvaluates("the text with that taken back", textIn(anArticle), `<p>a<img src="cid:1" alt="x" width="100">|</p>`)

	press("and give the field another text")

	quietBefore := len(p.complaints())

	p.run("another text", chromedp.Evaluate(`document.querySelector('`+anArticle+`').write('Other words')`, nil))
	p.chooseFrom("400 pixels wide")
	p.waitEvaluates("the other text", textIn(anArticle), `<p>|Other words</p>`)

	if said := p.complaints()[quietBefore:]; len(said) > 0 {
		t.Errorf("an entry about a picture that has gone breaks: %q", said)
	}

	p.writeIn(anArticle, `<p>a`+picture+`|</p>`)

	for _, tc := range []struct {
		what            string
		shift, disabled bool
		menus           string
	}{
		{"with Shift", true, false, "0"},
		{"in a field nobody can write in", false, true, "0"},
		{"in one that can be written in again", false, false, "1"},
	} {
		p.run("a press "+tc.what, chromedp.Evaluate(fmt.Sprintf(`((editor) => {
			const picture = editor.querySelector('img');
			const { left, top } = picture.getBoundingClientRect();

			editor.disabled = %t;
			picture.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: left + 9, clientY: top + 9, shiftKey: %t }));
		})(document.querySelector('%s'))`, tc.disabled, tc.shift, anArticle), nil))
		p.drawn()

		var menus string

		if p.run("look for a menu", chromedp.Evaluate(opened, &menus)); menus != tc.menus {
			t.Errorf("a press on a picture %s opens %s menus, want %s", tc.what, menus, tc.menus)
		}
	}
}

// On a telephone a picture is pressed with a finger: its menu and the boxes some of its
// entries open stand on the screen whole, with entries a finger can press, and go once the
// picture they are about has been scrolled out of the text's own window, which ends above
// the screen's.
func TestAPictureIsChangedOnATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTheTicketWithPictures()

	for _, language := range []string{"en", "de"} {
		p.run("a desktop", chromedp.EmulateViewport(1280, 900))
		p.chooseLanguage(language)
		p.goToAddress("tickets/1")
		p.waitShown(anArticle)

		for _, size := range [][2]int64{{360, 780}, {320, 640}, {640, 320}} {
			p.run("a telephone", chromedp.EmulateViewport(size[0], size[1], chromedp.EmulateMobile, chromedp.EmulateTouch))
			p.drawn()
			p.writeIn(anArticle, `<p>Before <img data-cid="1" alt="x" width="100"> and behind.|</p>`)

			for _, entry := range []int{0, 2, 10} { // the menu itself, and the entries for what the picture says and for its width
				p.run("press the picture", p.click(anArticle+" img"), chromedp.WaitVisible(pictureMenu, chromedp.ByQuery))

				if entry > 0 {
					p.run("open the box", p.click(fmt.Sprintf("%s > button:nth-of-type(%d)", pictureMenu, entry)), chromedp.WaitVisible(writtenBox, chromedp.ByQuery))
				}

				for _, problem := range p.menuFaults(anArticle) {
					t.Errorf("in %s at %d by %d what entry %d opens %s", language, size[0], size[1], entry, problem)
				}

				p.typeKeys("<Escape>")
				p.waitGone(pictureMenu)
			}
		}
	}

	p.run("a high telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("write on below it, and press it", chromedp.Evaluate(`document.querySelector('`+anArticle+`').putBelow(plainText('more\n\n'.repeat(60)))`, nil),
		p.click(anArticle+" img"), chromedp.WaitVisible(pictureMenu, chromedp.ByQuery))

	var above float64

	p.run("scroll the text until the picture is out of it", chromedp.Evaluate(`(({ surface }) => {
		const { bottom, height } = surface.querySelector('img').getBoundingClientRect();
		const { top } = surface.getBoundingClientRect();

		surface.scrollTop += bottom - top;

		return top - height;
	})(document.querySelector('`+anArticle+`'))`, &above))

	if above < 0 {
		t.Fatalf("the picture is scrolled %g pixels out of the screen as well", -above)
	}

	p.waitGone(pictureMenu)
}
