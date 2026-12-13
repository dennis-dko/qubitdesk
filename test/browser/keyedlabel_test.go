//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A label the script makes with its key comes back to the account's language
// when the browser speaks another.
//
// applyLanguage puts an element's English back from the copy it takes the first
// time it translates the element, because English has no dictionary. An element
// the script makes with its key and t() is made in the language of the moment -
// and on a German browser the sheet cards' import windows and every export menu
// are made after the German dictionary has been applied, before the account is
// known. So the copy taken was German, or none was taken at all, and an account
// that reads in English found "Alles" and "Aktuelle Seite" under every export,
// and "Was die Datei bewirken würde" over the import of projects, accounts and
// roles.
//
// The English of every t() lookup is read out of the script the page was served,
// as the label sweep beside it does, so the next element made this way is held
// as well as the four this was found on.
func TestAKeyedLabelMadeInTheBrowsersLanguageComesBackToTheAccounts(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("keep English on the account", chromedp.Evaluate(
		`api('/me/language', { method: 'PUT', body: JSON.stringify({ language: 'en' }) }).then(() => true)`,
		nil, awaitPromise))

	p.run("open the page again in a German browser", speakingGerman())
	p.reload()
	p.settled()
	p.waitUntil("the account's language to be applied",
		`Boolean(me.user) && document.documentElement.lang === 'en'`)

	var spokeGerman bool

	p.run("ask whether the page spoke German before the account was known", chromedp.Evaluate(
		`navigator.languages[0] === 'de-DE' && Boolean(dictionaries.de)`, &spokeGerman))

	if !spokeGerman {
		t.Fatal("the page never spoke German before the sign-in, so this case checks nothing")
	}

	type stale struct {
		Where string `json:"where"`
		Key   string `json:"key"`
		Said  string `json:"said"`
	}

	var found struct {
		English int     `json:"english"`
		Keyed   int     `json:"keyed"`
		Stale   []stale `json:"stale"`
	}

	p.awaitJSON(`(async () => {
		const script = await (await fetch('/app.js')).text();
		const german = await (await fetch('/i18n/de.json')).json();

		const english = new Map();
		for (const [, key, text] of script.matchAll(/\bt\('([\w.]+)',\s*'((?:[^'\\]|\\.)*)'\)/g)) {
			const words = text.replace(/\\'/g, "'");
			if (german[key] !== undefined && german[key] !== words) english.set(key, words);
		}

		const describe = (node) => node.id ? '#' + node.id
			: node.tagName.toLowerCase() + (node.className && typeof node.className === 'string' ? '.' + node.className.trim().split(/\s+/).join('.') : '')
				+ (node.closest('[id]') ? ' in #' + node.closest('[id]').id : '');

		const stale = [];
		let keyed = 0;

		for (const node of document.querySelectorAll('[data-i18n]')) {
			const key = node.dataset.i18n;
			if (!english.has(key)) continue;

			keyed++;
			const said = leadingText(node).trim();
			if (said === german[key]) stale.push({ where: describe(node), key, said });
		}

		return { english: english.size, keyed, stale };
	})()`, &found)

	if found.English < 100 || found.Keyed < 20 {
		t.Fatalf("read %d English lookups and %d keyed elements, too few for this case to "+
			"be reading the script and the page correctly", found.English, found.Keyed)
	}

	for _, s := range found.Stale {
		t.Errorf("%s still says %q on a page in English; %s is its German", s.Where, s.Said, s.Key)
	}
}
