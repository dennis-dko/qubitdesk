//go:build browser

package browser

import (
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// A ticket is printed from its head and one of its articles from its card. Each is saved
// as a PDF in the language the page is read in, whatever the account has been given
// elsewhere since, and is named after the ticket, the article and the moment in the
// reader's zone. The button is off while the server prints, and has its focus back
// afterwards.
func TestATicketAndOneOfItsArticlesArePrinted(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithFiles + `
		await api('/me/timezone', { method: 'PUT', body: JSON.stringify({ timezone: 'Pacific/Kiritimati' }) });`)

	p.chooseLanguage("de")

	saved := p.takeDownloads()

	var number string

	p.awaitJSON(`api('/me/language', { method: 'PUT', body: JSON.stringify({ language: 'en' }) })
		.then(() => api('/tickets/1')).then((ticket) => ticket.number)`, &number)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "The photos")

	p.run("have the server take its time", chromedp.Evaluate(`(() => {
		const server = reach;

		reach = async (url, options) => {
			if (url.includes('/print')) await new Promise((answer) => { window.answerIt = answer; });

			return server(url, options);
		};
	})()`, nil), chromedp.Evaluate(`document.querySelector('[data-article="2"] details').open = true`, nil))

	stamp := func() string { return time.Now().In(time.FixedZone("", 14*60*60)).Format("20060102_1504") }

	for _, printed := range []struct {
		button, said, named string
		articles            []string
	}{
		{"#ticket-print", "Ticket wurde gedruckt", "Ticket_" + number, []string{"Artikel #1", "Artikel #2", "Artikel #3"}},
		{`[data-article="2"] .row > button:last-child`, "Artikel wurde gedruckt", "Ticket_" + number + "_2", []string{"Artikel #2"}},
	} {
		moments := []string{stamp()}

		p.run("print from the keyboard", chromedp.Evaluate(`window.answerIt = null`, nil),
			chromedp.Focus(printed.button, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
		p.waitEvaluates("whether the button is off while the server prints",
			`String(Boolean(window.answerIt) && document.querySelector(`+jsString(printed.button)+`).disabled)`, "true")

		moments = append(moments, stamp())

		p.run("have it answer", chromedp.Evaluate(`window.answerIt()`, nil))
		p.waitForText("#toast", printed.said)

		name, holds := saved.next(".pdf")

		if !slices.ContainsFunc(moments, func(moment string) bool { return name == printed.named+"_"+moment+".pdf" }) {
			t.Errorf("the print is called %q, want %s and one of the moments %q", name, printed.named, moments)
		}

		file := pdftest.Read(t, holds)
		articles := regexp.MustCompile(`Artikel #\d`).FindAllString(file.Text(), -1)

		if file.Language != "de" || !slices.Equal(articles, printed.articles) {
			t.Errorf("%s holds %q in %q, want %q in German", name, articles, file.Language, printed.articles)
		}

		if focused := p.focusOnceBack(printed.button); focused != printed.button {
			t.Errorf("after printing the focus is on %q rather than on the button that was pressed", focused)
		}
	}
}
