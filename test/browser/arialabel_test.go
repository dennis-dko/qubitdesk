//go:build browser

package browser

import (
	"encoding/json"
	"testing"

	"github.com/chromedp/chromedp"
)

// A label read only by assistive technology comes back to English with the rest
// of the page.
//
// applyLanguage translates four kinds of thing, and three of them take a copy of
// the English source the first time they are translated and put it back when the
// dictionary has nothing: the element text, the placeholder, the title. The
// fourth, aria-label, does neither - it assigns when there is a translation and
// does nothing at all when there is not.
//
// English has no dictionary, so that "nothing" is exactly what
// English is. Going to German and back therefore left every translated
// aria-label in German on an otherwise English page. Six elements carry one,
// among them the navigation menu, the appearance picker and the language picker
// itself - so the control somebody uses to get back to English is the one that
// stays German, and only for the readers who cannot see the label beside it.
//
// Checked on the language picker because its label is the one this case can be
// sure of, and the failure is the same for all six.
func TestATranslatedAriaLabelComesBackToEnglish(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	read := func(what string) string {
		t.Helper()

		var out string

		p.run("read the label "+what, chromedp.Evaluate(
			`document.querySelector('#language-picker').getAttribute('aria-label') ?? ''`,
			&out))

		return out
	}

	english := read("to begin with")

	if english == "" {
		t.Fatal("the language picker has no aria-label at all, so this case is not " +
			"measuring what it thinks it is")
	}

	p.chooseLanguage("de")

	german := read("in German")

	if german == english {
		t.Fatalf("the label did not change with the language (still %q), so going "+
			"back cannot be tested", english)
	}

	p.chooseLanguage("en")

	back := read("back in English")

	if back != english {
		t.Errorf("after German and back the label reads %q rather than %q. "+
			"applyLanguage keeps a copy of the English source for the text, the "+
			"placeholder and the title and puts it back when the dictionary is "+
			"empty; the aria-label is the one that does not, and English is exactly "+
			"the empty dictionary", back, english)
	}
}

// And the same for every element that carries one, so the next translated label
// is covered rather than only the one this was found on.
func TestNoTranslatedAriaLabelIsLeftInTheOtherLanguage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	labels := func(when string) map[string]string {
		t.Helper()

		var out string

		p.run("read every label "+when, chromedp.Evaluate(`JSON.stringify(
			Object.fromEntries([...document.querySelectorAll('[data-i18n-aria]')]
				.map((n) => [n.dataset.i18nAria, n.getAttribute('aria-label') ?? ''])))`,
			&out))

		var read map[string]string

		if err := json.Unmarshal([]byte(out), &read); err != nil {
			t.Fatalf("reading the labels (%q): %v", out, err)
		}

		return read
	}

	before := labels("to begin with")

	if len(before) == 0 {
		t.Fatal("no element carries a translated aria-label, so this case checks nothing")
	}

	p.chooseLanguage("de")
	p.chooseLanguage("en")

	after := labels("after German and back")

	for key, was := range before {
		if after[key] == was {
			continue
		}

		t.Errorf("%s reads %q after German and back, where it began as %q",
			key, after[key], was)
	}
}

// No label the script wrote stays in the language it was written in.
//
// The two cases above hold the elements that carry a key, which applyLanguage
// translates on every change. An element the script labels with t() and never
// labels again is outside both: it says what the language was when it was made.
// Most are made again by a redraw; the ones made once - at start, before the
// reader's dictionary has arrived, or the first time a table is filled - kept
// their first words. A password eye said "Show the password" under the pointer
// of a German page.
//
// So this asks the page for the English of every t() lookup in the script it
// was served, and fails on an aria-label or a title still saying one of them
// once the page is German, where the German says something else. A table is
// filled before the switch, because a heading made once is made with the first
// rows.
func TestNoLabelTheScriptWroteStaysInTheLanguageItWasWrittenIn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	var made bool

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Labels', queueId: queue.id, body: 'Read in two languages.' }) });
		return true;
	})()`, &made)
	p.reload()
	p.settled()
	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`))
	p.waitForFilled("#table-tickets tbody")

	p.chooseLanguage("de")

	type stale struct {
		Where string `json:"where"`
		Attr  string `json:"attr"`
		Value string `json:"value"`
		Key   string `json:"key"`
	}

	var found struct {
		English int     `json:"english"`
		Labels  int     `json:"labels"`
		Stale   []stale `json:"stale"`
	}

	p.awaitJSON(`(async () => {
		const script = await (await fetch('/app.js')).text();
		const german = await (await fetch('/i18n/de.json')).json();

		const english = new Map();
		for (const [, key, text] of script.matchAll(/\bt\('([\w.]+)',\s*'((?:[^'\\]|\\.)*)'\)/g)) {
			const words = text.replace(/\\'/g, "'");
			if (german[key] !== undefined && german[key] !== words) english.set(words, key);
		}

		const describe = (node) => node.id ? '#' + node.id
			: node.tagName.toLowerCase() + (node.className && typeof node.className === 'string' ? '.' + node.className.trim().split(/\s+/).join('.') : '')
				+ (node.closest('[id]') ? ' in #' + node.closest('[id]').id : '');

		const stale = [];
		let labels = 0;

		for (const node of document.querySelectorAll('[aria-label], [title]')) {
			for (const attr of ['aria-label', 'title']) {
				const value = node.getAttribute(attr);
				if (!value) continue;

				labels++;
				if (english.has(value)) stale.push({ where: describe(node), attr, value, key: english.get(value) });
			}
		}

		return { english: english.size, labels, stale };
	})()`, &found)

	if found.English < 100 || found.Labels < 20 {
		t.Fatalf("read %d English lookups and %d labels, too few for this case to be "+
			"reading the script and the page correctly", found.English, found.Labels)
	}

	for _, s := range found.Stale {
		t.Errorf("%s still has the %s %q on a German page; %s says it in German",
			s.Where, s.Attr, s.Value, s.Key)
	}
}
