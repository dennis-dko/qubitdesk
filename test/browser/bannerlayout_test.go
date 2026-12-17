//go:build browser

package browser

import (
	"fmt"
	"math"
	"testing"

	"github.com/chromedp/chromedp"
)

// TestEveryBannerStandsAsWideAsItsCards holds every banner, whoever fills it, to
// the cards it stands over - the screens' cards, or the sign-in card on the
// sign-in screen - as the maintainer asked on 2026-12-02. The notice that the
// installation cannot be reached was left out of the sign-in card's width: 1,040
// pixels over a card of 680 on a desktop, and narrower than the card on a
// telephone.
func TestEveryBannerStandsAsWideAsItsCards(t *testing.T) {
	t.Parallel()

	p := open(t)

	type span struct {
		ID    string  `json:"id"`
		Left  float64 `json:"left"`
		Right float64 `json:"right"`
	}

	measure := func(screen, cards string) []span {
		var got []span

		p.awaitJSON(`(async () => {
			for (const banner of document.querySelectorAll('`+screen+` .banner')) {
				banner.hidden = false;
				if (!banner.textContent.trim()) banner.textContent = 'A notice.';
			}
			await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
			const card = [...document.querySelectorAll('`+cards+`')].find((c) => c.getBoundingClientRect().width > 0);
			const out = [];
			const edges = (id, e) => { const r = e.getBoundingClientRect(); out.push({ id, left: r.left, right: r.right }); };
			edges('the card', card);
			for (const banner of document.querySelectorAll('`+screen+` .banner')) edges(banner.id, banner);
			return out;
		})()`, &got)

		return got
	}

	check := func(where string, got []span) {
		card := got[0]

		for _, banner := range got[1:] {
			if math.Abs(banner.Left-card.Left) > 1 || math.Abs(banner.Right-card.Right) > 1 {
				t.Errorf("%s: #%s runs from %.0f to %.0f and the card from %.0f to %.0f",
					where, banner.ID, banner.Left, banner.Right, card.Left, card.Right)
			}
		}
	}

	for _, width := range []int64{1280, 390} {
		p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 900))
		check(fmt.Sprintf("sign-in at %dpx", width), measure("#login-screen", "#login-screen .login-card"))
	}

	p.run("a desktop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()

	for _, width := range []int64{1600, 1280, 390} {
		p.run(fmt.Sprintf("%dpx", width), chromedp.EmulateViewport(width, 900))
		check(fmt.Sprintf("the first screen at %dpx", width), measure("body > :not(#login-screen)", "main .view:not([hidden]) .card"))
	}
}

// TestABannerPutsEachSentenceOnALineOfItsOwn holds a banner's words to what the
// maintainer asked on 2026-12-02: a break after every sentence, rather than
// sentences running on into one another. An abbreviation is not the end of a
// sentence, so "Ticket Nr. 42" stays together.
func TestABannerPutsEachSentenceOnALineOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a desktop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()
	p.chooseLanguage("de")

	var lines struct {
		First    float64 `json:"first"`
		Unit     float64 `json:"unit"`
		Second   float64 `json:"second"`
		Third    float64 `json:"third"`
		LineSize float64 `json:"lineSize"`
	}

	p.awaitJSON(`(async () => {
		const banner = document.querySelector('#release-banner');
		banner.hidden = false;
		const text = document.querySelector('#release-text');
		text.textContent = 'Erster Satz mit Ticket Nr. 42 offen. Zweiter Satz! Dritter Satz.';
		await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
		const top = (word) => {
			const walker = document.createTreeWalker(text, NodeFilter.SHOW_TEXT);
			while (walker.nextNode()) {
				const at = walker.currentNode.data.indexOf(word);
				if (at < 0) continue;
				const range = document.createRange();
				range.setStart(walker.currentNode, at);
				range.setEnd(walker.currentNode, at + 1);
				return range.getBoundingClientRect().top;
			}
			return NaN;
		};
		return { first: top('Erster'), unit: top('42'), second: top('Zweiter'), third: top('Dritter'),
			lineSize: parseFloat(getComputedStyle(text).lineHeight) || 20 };
	})()`, &lines)

	if lines.Unit != lines.First {
		t.Errorf("\"Ticket Nr. 42\" was broken after the abbreviation: line %.0f against %.0f", lines.Unit, lines.First)
	}

	if lines.Second < lines.First+lines.LineSize*0.8 || lines.Third < lines.Second+lines.LineSize*0.8 {
		t.Errorf("the sentences run on: they start at %.0f, %.0f and %.0f, a line being %.0f",
			lines.First, lines.Second, lines.Third, lines.LineSize)
	}

	// A banner whose words come from the markup is translated whole. Broken into
	// a sentence a line, its English had become several pieces, and the
	// translation took the place of the first alone: the rights notice read its
	// German and then "Reload the page to see it."
	var said struct {
		Shown string `json:"shown"`
		Want  string `json:"want"`
	}

	p.evalJSON(`JSON.stringify({
		shown: document.querySelector('[data-i18n="msg.rightsChanged"]').textContent,
		want: t('msg.rightsChanged', ''),
	})`, &said)

	if said.Want == "" || said.Shown != said.Want {
		t.Errorf("the rights notice reads %q in German, want %q", said.Shown, said.Want)
	}
}
