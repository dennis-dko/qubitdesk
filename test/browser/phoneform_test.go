//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// Every form fits a telephone: nothing in it scrolls sideways or reaches past
// the window, and a button's words stand on one line.
//
// The maintainer found the booking form's correction scrolling sideways in the
// Android app of the time recording this was cloned from on 2026-12-09: its
// three buttons stood in a row that did not wrap, so "Save as template" was
// squeezed onto three lines at 111 pixels of a 282-pixel row and "cancel
// editing" ran 23 pixels past a 360-pixel screen.
// TestNothingIsWiderThanTheScreen could not see it, because a window scrolls
// inside itself and leaves the page as wide as the screen.
//
// One line, and not merely the whole row before a label folds: four German
// labels longer than a telephone's row still folded once the row wrapped, and
// the maintainer chose on 2026-12-10 (D20) to word them shorter rather than let
// them stand on two lines. A label added later that cannot stand on one line
// at 320 pixels is the next one to word shorter.
//
// Every form is measured where it stands on its screen, and again in the window
// a correction opens in, with its way to give up shown, because that is the
// widest it gets. Read off the page rather than listed, so a form added later
// is measured without anybody remembering to.
func TestEveryFormFitsATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.signInScreenFits(t)

	p.readyAdmin()
	p.everyFormFits(t, "the administrator")

	p.becomeWorker()
	p.everyFormFits(t, "an ordinary account")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signInScreenFits(t)
}

// signInScreenFits measures the sign-in screen where it stands, in the language
// it is in, at the two narrowest telephones. Its form never opens in a window,
// so windowsOfEveryForm leaves it out: there it stood in a narrower card than it
// ever does, and folded a label the real screen does not.
func (p *page) signInScreenFits(t *testing.T) {
	t.Helper()

	var language string

	p.run("read the language", chromedp.Evaluate(`document.documentElement.lang`, &language))

	for _, width := range []int64{360, 320} {
		p.run("a telephone", chromedp.EmulateViewport(width, 760, chromedp.EmulateMobile, chromedp.EmulateTouch))
		p.reportWhatDoesNotFit(t, "nobody signed in", language, width,
			`fitsOnAPhone('the sign-in screen', document.querySelector('#login-screen'))`)
	}

	p.run("back to a desktop", chromedp.EmulateViewport(1280, 900))
}

// everyFormFits measures every screen, every tab on it and every form in a
// window, in both languages at the two narrowest telephones, and goes back to a
// desktop, where the language picker and the way out are not folded away.
func (p *page) everyFormFits(t *testing.T, who string) {
	t.Helper()

	for _, language := range []string{"en", "de"} {
		p.run("a desktop", chromedp.EmulateViewport(1280, 900))
		p.chooseLanguage(language)

		var views []string

		p.evalJSON(`JSON.stringify([...document.querySelectorAll('.tab[data-view]')]
			.filter((tab) => !tab.hidden).map((tab) => tab.dataset.view))`, &views)

		if len(views) < 3 {
			t.Fatalf("%s is offered %d screens; the tabs are being read wrongly", who, len(views))
		}

		for _, width := range []int64{360, 320} {
			p.run("a telephone", chromedp.EmulateViewport(width, 760, chromedp.EmulateMobile, chromedp.EmulateTouch))

			for _, view := range views {
				p.run("open "+view, chromedp.Evaluate(fmt.Sprintf("switchView(%q)", view), nil))
				p.atRest()

				var tabs []string

				p.evalJSON(`JSON.stringify([...(document.querySelector('.view:not([hidden])')
					?.querySelectorAll('.screen-tabs [role="tab"]') ?? [])]
					.filter((tab) => tab.getClientRects().length).map((tab) => tab.dataset.cardTab))`, &tabs)

				if len(tabs) == 0 {
					tabs = []string{""}
				}

				for _, tab := range tabs {
					where := view

					if tab != "" {
						where += "/" + tab

						p.run("open the tab "+tab, chromedp.Evaluate(fmt.Sprintf(
							"showScreenTab(document.querySelector('.view:not([hidden])'), %q, { remember: false })", tab), nil))
					}

					p.reportWhatDoesNotFit(t, who, language, width,
						fmt.Sprintf("fitsOnAPhone(%q, document.querySelector('main'))", where))
				}
			}

			p.reportWhatDoesNotFit(t, who, language, width, windowsOfEveryForm)
		}
	}

	p.run("back to a desktop", chromedp.EmulateViewport(1280, 900))
}

// windowsOfEveryForm puts every form but the sign-in form in the window a
// correction opens in, its hidden way to give up shown, and hands back what
// fitsOnAPhone measured there.
const windowsOfEveryForm = `(() => {
	const found = [];

	for (const form of document.querySelectorAll('form[id]')) {
		if (form.closest('.form-overlay, #login-screen')) continue;

		const cancels = [...form.querySelectorAll('button[hidden][id$="-cancel"]')];
		cancels.forEach((button) => { button.hidden = false; });

		openFormPopup(form, () => closeFormPopup(form));

		try {
			const overlay = [...document.querySelectorAll('.form-overlay')].at(-1);
			found.push(...fitsOnAPhone('the window of #' + form.getAttribute('id'), overlay));
		} finally {
			closeFormPopup(form);
			cancels.forEach((button) => { button.hidden = true; });
		}
	}

	return found;
})()`

// fitsOnAPhone is the measure, defined in the page: what under root scrolls
// sideways, reaches past either edge of the window, or is a button whose words
// are folded onto more than one line.
//
// Three things scroll sideways on purpose and are left out with what they
// hold: a table in its box, the year's tiles and a chart, each of which says so
// in app.css. A button holding blocks of its own - a day in the calendar - has
// lines by design.
const fitsOnAPhone = `window.fitsOnAPhone = (where, root) => {
	const sideways = '.table-wrap, .year-wrap, .chart-wrap';
	const width = document.documentElement.clientWidth;
	const found = [];

	const shown = (node) => node.getClientRects().length > 0 && getComputedStyle(node).visibility !== 'hidden';
	const name = (node) => node.tagName.toLowerCase() +
		(node.getAttribute('id') ? '#' + node.getAttribute('id') : '') +
		(typeof node.className === 'string' && node.className.trim() ? '.' + node.className.trim().split(/\s+/).join('.') : '');
	const words = (node) => node.textContent.trim().replace(/\s+/g, ' ');

	const holdsBlocks = (button) => [...button.querySelectorAll('*')].some((inner) =>
		/^(block|flex|grid|table|list-item)$/.test(getComputedStyle(inner).display) && inner.textContent.trim());

	const lines = (node) => {
		const tops = [];
		const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);

		for (let text = walker.nextNode(); text; text = walker.nextNode()) {
			if (!text.textContent.trim()) continue;

			const range = document.createRange();
			range.selectNodeContents(text);

			for (const rect of range.getClientRects()) if (rect.width > 0) tops.push(rect.top);
		}

		return tops.sort((a, b) => a - b).filter((top, i, all) => i === 0 || top - all[i - 1] > 3).length;
	};

	const room = (node) => {
		const style = getComputedStyle(node);

		return node.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
	};

	for (const node of [root, ...root.querySelectorAll('*')]) {
		if (!shown(node) || node.closest(sideways)) continue;

		if (/auto|scroll/.test(getComputedStyle(node).overflowX) && node.scrollWidth > node.clientWidth + 1) {
			found.push(where + ': ' + name(node) + ' scrolls sideways by ' + (node.scrollWidth - node.clientWidth) + 'px');
		}

		const box = node.getBoundingClientRect();

		if (node.children.length === 0 && words(node) && (box.right > width + 1 || box.left < -1)) {
			found.push(where + ': "' + words(node).slice(0, 50) + '" reaches ' +
				Math.round(box.right > width ? box.right - width : -box.left) + 'px past the window');
		}

		if (node.tagName === 'BUTTON' && words(node) && !holdsBlocks(node) && lines(node) > 1) {
			found.push(where + ': "' + words(node) + '" is folded onto ' + lines(node) + ' lines in ' +
				Math.round(box.width) + 'px of a ' + Math.round(room(node.parentElement)) + 'px row');
		}
	}

	return found;
}`

// reportWhatDoesNotFit defines the measure in the page, runs an expression
// that hands back what it found, and reports each finding.
//
// It lets the page draw first. A screen or a tab shown a moment ago is laid out
// at the next frame, and the observers that fit a table's pager answer before
// that frame is painted - so measured in between, the statistics' pager stood
// 21 pixels past a telephone's edge, which nobody is ever shown. Only under a
// full suite's load did no frame fall between showing the tab and measuring it,
// so the case failed there and passed alone.
func (p *page) reportWhatDoesNotFit(t *testing.T, who, language string, width int64, expression string) {
	t.Helper()

	var found []string

	p.run("let the page draw", chromedp.Evaluate(
		`new Promise((drawn) => requestAnimationFrame(() => requestAnimationFrame(() => drawn(true))))`,
		nil, awaitPromise))
	p.run("define the measure", chromedp.Evaluate(fitsOnAPhone, nil))
	p.evalJSON("JSON.stringify("+expression+")", &found)

	for _, problem := range found {
		t.Errorf("as %s in %s at %dpx: %s", who, language, width, problem)
	}
}
