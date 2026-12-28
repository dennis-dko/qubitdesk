//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// theHelp is what the help offers, a line for each group: what it is called, and each of its
// lines with where it leads outside, in which language where that is said, and how.
const theHelp = `[...document.querySelectorAll('#help-groups > .help-group')].map((group) =>
	group.querySelector('h3').textContent + ': ' + [...group.querySelectorAll('.link')].map((line) => line.textContent
		+ (line.href ? ' = ' + [line.href, line.hreflang, line.target, line.rel].filter(Boolean).join(' ') : ''))
		.join(', ')).join('\n')`

// theManuals is the help's line of the manuals, each with its address and the language that is in.
const theManuals = `[...document.querySelectorAll('#help-groups > .help-group')]
	.filter((group) => /^(Manuals|Handbücher)$/.test(group.querySelector('h3').textContent))
	.flatMap((group) => [...group.querySelectorAll('a')])
	.map((line) => [line.textContent, line.href, line.hreflang].join(' ')).join('\n')`

// theVersion is what the greeting says of the version that is running, and where that leads.
const theVersion = `document.querySelector('#welcome-version').checkVisibility()
	? [...document.querySelector('#welcome-version').childNodes].map((part) => part.href ?? part.textContent.trim())
		.filter(Boolean).join(' ')
	: ''`

// The menu behind the account's picture leads to the help from every screen: the greeting,
// and under it where the app, the community, the manuals and the keys are found. What is the
// page's own
// is opened there, on its tab, and what is not leads to a tab of its own in the browser.
func TestTheHelpIsBehindTheAccountsPicture(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("the knowledge base", p.openScreen("faq"))
	p.run("open the help", p.openFromTheAccount("welcome"), chromedp.WaitVisible("#view-welcome", chromedp.ByID))
	p.waitGone("#topbar-controls")

	p.waitEvaluates("what the help offers", theHelp, "App: QubitDesk for Android\n"+
		"Community: Questions and ideas on GitHub ↗ = "+
		"https://github.com/dennis-dko/qubitdesk/issues _blank noopener noreferrer\n"+
		"Manuals: Application ↗ = "+
		"https://github.com/dennis-dko/qubitdesk/blob/main/doc/feature.md en _blank noopener noreferrer, "+
		"Administration ↗ = "+
		"https://github.com/dennis-dko/qubitdesk/blob/main/deploy/OPERATION.md en _blank noopener noreferrer\n"+
		"Tips: Keyboard shortcuts")
	p.waitEvaluates("where the reader is, on the bar and in the address",
		`document.querySelector('#who').classList.contains('current') + ' ' + location.hash`, "true #welcome")

	for _, line := range []struct{ words, card string }{
		{"QubitDesk for Android", "#install-card"},
		{"Keyboard shortcuts", "#shortcuts-card"},
	} {
		if p.visible(line.card) {
			t.Fatalf("%s is on show before its line in the help is pressed", line.card)
		}

		p.run("press "+line.words, chromedp.Evaluate(`[...document.querySelectorAll('#help-groups button')]
			.find((button) => button.textContent === `+jsString(line.words)+`).click()`, nil))
		p.waitShown(line.card)
		p.run("back to the help", p.openFromTheAccount("welcome"), chromedp.WaitVisible("#view-welcome", chromedp.ByID))
	}
}

// The greeting says which version is running. Where that is a release it leads to what
// changed in it, and where every version is listed in any case: a build made between two
// releases has no page of its own.
func TestTheGreetingSaysWhichVersionIsRunning(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	const all = "https://github.com/dennis-dko/qubitdesk/releases"

	for _, build := range []struct{ version, want string }{
		{"v1.2.3", "Version v1.2.3 " + all + "/tag/v1.2.3 " + all},
		{"v1.2.3-4-gabcdef0", "Version v1.2.3-4-gabcdef0 " + all},
		{"dev", "Version dev " + all},
	} {
		p.run("run "+build.version, chromedp.Evaluate(
			`lastBranding = { ...lastBranding, version: `+jsString(build.version)+` }; switchView('faq'); switchView('welcome')`, nil))
		p.waitEvaluates("what the greeting says of "+build.version, theVersion, build.want)
	}
}

// The help leads to the manuals where the installation keeps them, each in the reader's
// language where it is written in it, else in English, else in whichever it is written in -
// and then says which. A customer is led to the portal's alone.
func TestTheHelpLeadsToTheManualsInTheReadersLanguage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var kept bool

	p.awaitJSON(`(async () => {
		const keep = (name, value) => api('/settings/sysconfig/' + name, { method: 'PUT', body: JSON.stringify({ value }) });
		await keep('Help::UserManual', { en: 'https://help.example/agents', de: 'https://hilfe.example/agenten' });
		await keep('Help::AdminManual', { en: 'https://help.example/admins' });
		await keep('Help::PortalManual', { de: 'https://hilfe.example/portal' });
		await refreshAll();
		return true;
	})()`, &kept)

	p.showView("welcome")
	p.waitEvaluates("the manuals of an English reader", theManuals, "Application ↗ https://help.example/agents en\n"+
		"Administration ↗ https://help.example/admins en\n"+
		"Customer portal (Deutsch) ↗ https://hilfe.example/portal de")

	p.chooseLanguage("de")
	p.showView("welcome")
	p.waitEvaluates("the manuals of a German reader", theManuals, "Anwendung ↗ https://hilfe.example/agenten de\n"+
		"Administration (English) ↗ https://help.example/admins en\n"+
		"Kundenportal ↗ https://hilfe.example/portal de")

	p.becomeCustomer()
	p.run("open the help", p.openFromTheAccount("welcome"), chromedp.WaitVisible("#view-welcome", chromedp.ByID))
	p.waitEvaluates("the manuals of a customer", theManuals, "Customer portal (Deutsch) ↗ https://hilfe.example/portal de")
}

// A customer's help names what is theirs: the app shows them the portal, and the keys act in
// it. What changed from version to version, and where QubitDesk is asked about, is for those
// who work with it - and so are the manuals that ship, the portal having none of its own.
func TestACustomersHelpNamesWhatIsTheirs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomer()
	p.run("open the help", p.openFromTheAccount("welcome"), chromedp.WaitVisible("#view-welcome", chromedp.ByID))

	p.waitEvaluates("what the help offers a customer", theHelp, "App: QubitDesk for Android\nTips: Keyboard shortcuts")
	p.waitEvaluates("what the greeting says of the version", theVersion, "")
}

// On a telephone the help is in More's sheet with the account's other places, before the way
// out, and each of its lines is high enough for a thumb and stays within the screen.
func TestTheHelpFitsATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open More", p.click("#nav-toggle"))
	p.waitShown("#sheet-account")
	p.waitEvaluates("what stands at the foot of More's sheet",
		`[...document.querySelectorAll('#sheet-account button')].filter((button) => button.checkVisibility())
			.map((button) => button.textContent.trim()).join(', ')`, "Mein Konto, Einstellungen, Hilfe, Abmelden")

	p.run("open the help", p.click(`#account-places .tab[data-view="welcome"]`), chromedp.WaitVisible("#help-card", chromedp.ByID))
	p.waitGone("#tabs")
	p.waitEvaluates("lines a thumb misses or the screen cuts off", `[...document.querySelectorAll('#help-groups .link, #welcome-version a')]
		.filter((line) => {
			const { height, left, right } = line.getBoundingClientRect();
			return height < 44 || left < 0 || right > innerWidth;
		}).map((line) => line.textContent).join(', ')`, "")
	p.saveShot(t, "help-phone.png")
}
