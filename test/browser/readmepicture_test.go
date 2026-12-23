//go:build browser

package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/oidctest"
)

// readmePictures names the directory the README's pictures are written to.
const readmePictures = "QUBITDESK_README_PICTURES"

// The README's pictures are taken from the application rather than drawn.
//
// A screenshot in a README is a claim about what the application looks like, and
// it goes stale the way a comment does: silently, while everything around it
// moves on. So none of them is edited by hand. This installs QubitDesk the way
// somebody trying it out does - no database, the installer answered with the
// demo - and photographs the screens that show the help desk the demo fills in:
// tickets in conversation with their customers, an answer as it is written,
// configuration items, a change carried out in work orders, the knowledge base,
// and the portal a customer signs in to. A changed screen is one command away from
// a new picture: task readme:pictures.
//
// It is a camera rather than a check, so it runs only when asked and skips
// everywhere else, CI included. What it would assert is asserted screen by
// screen by the cases beside it.
func TestTheReadmePicturesAreTakenFromTheApplication(t *testing.T) {
	into := os.Getenv(readmePictures)
	if into == "" {
		t.Skip("takes the README's pictures only when asked: task readme:pictures")
	}

	if err := os.MkdirAll(into, 0o750); err != nil {
		t.Fatalf("cannot create %s: %v", into, err)
	}

	zone := afternoon(time.Now())
	provider := oidctest.Start(t)

	// INFO, so the live log has the request lines an administrator would see.
	p := openTheDemo(t, "LOG_LEVEL=INFO")
	p.run("a desktop in the afternoon", chromedp.EmulateViewport(1440, 900),
		emulation.SetTimezoneOverride(zone))

	p.readyAdmin()
	p.awaitJSON(fmt.Sprintf(theInstallation, strconv.Quote(zone), strconv.Quote(provider.URL),
		strconv.Quote(oidctest.ClientID), strconv.Quote(oidctest.ClientSecret)), nil)
	p.reload()
	p.settled()
	p.chooseTheme("light")

	p.showView("overview")
	p.shoot(into, "overview")
	p.chooseTheme("dark")
	p.shoot(into, "overview-dark")
	p.chooseTheme("light")

	p.showTabOf("#report-card")
	p.shootCard(into, "report", "#report-card")

	// Back to the glance: a screen comes back on the tab it was left on, and the
	// German picture further down is of the glance.
	p.showTabOf("#overview-mine-card")

	// On a screen wide enough for the content column to reach its 1,440 pixels,
	// where the list shows every column: below 1,929 pixels it scrolls sideways,
	// which doc/audit-open.md puts to the maintainer.
	p.run("a wide screen", chromedp.EmulateViewport(2600, 1000))
	p.showView("tickets")
	p.run("fold the criteria away", chromedp.Evaluate(
		`document.querySelectorAll('#ticket-list-card details').forEach((more) => { more.open = false; })`, nil))
	p.shootCard(into, "ticketlist", "#ticket-list-card")
	p.run("a desktop again", chromedp.EmulateViewport(1440, 900))
	p.pressRowOf("#table-tickets", "The VPN connection drops")
	p.waitShown("#ticket-articles")
	p.shootCard(into, "ticket", "#ticket-detail",
		"#form-article", "#ticket-history", "#ticket-links", "#form-ticket-merge")
	p.startFromTheTemplate("Ask for details")
	p.shootCard(into, "answer", "#form-article")

	p.showView("assets")
	p.shootCard(into, "inventory", "#configitem-card")

	p.showView("changes")
	p.pressRowOf("#table-itsmchange", "Renew the certificate")
	p.waitShown("#itsmchange-workorders")
	p.shootCard(into, "change", "#itsmchange-detail",
		"#itsmchange-fields .grid > label:not(:first-child)", "#form-itsmchange > .row", "#itsmchange-links")

	p.showView("faq")
	p.shootCard(into, "faq", "#faq-card")
	p.pressRowOf("#table-faq", "Connecting to the VPN")
	p.waitShown("#faq-article")
	p.shootCard(into, "article", "#faq-article")

	p.showView("admin")
	p.showTabOf("#log-card")
	p.shootCard(into, "log", "#log-card")

	p.chooseLanguage("de")
	p.showView("overview")
	p.shoot(into, "overview-de")
	p.chooseLanguage("en")

	p.becomeTheDemoCustomer()
	p.showView("portal")
	p.shoot(into, "portal")

	// A conversation reads on a telephone where a table of tickets scrolls
	// sideways in its box.
	p.pressRowOf("#table-portal", "The VPN connection drops")
	p.waitShown("#portal-ticket")
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateScale(2)))
	p.shootAt(into, "phone", "#portal-ticket")

	// The whole sign-in screen rather than its card, for the sky behind it - in a
	// narrower window than the rest, so the card is not lost in it.
	p.run("a smaller window", chromedp.EmulateViewport(1040, 760))
	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.shoot(into, "signin")

	photographTheInstaller(t, into, zone)
}

// openTheDemo starts an instance the way somebody trying QubitDesk out does -
// no database, the installer answered with SQLite and the demo, in English -
// and a browser on it, signed in to nothing.
func openTheDemo(t *testing.T, env ...string) *page {
	t.Helper()

	app := harness.StartUnconfigured(t, env...)

	answer, err := json.Marshal(map[string]any{"dialect": "sqlite", "name": "demo", "demo": true, "language": "en"})
	if err != nil {
		t.Fatal(err)
	}

	request, err := http.NewRequest(http.MethodPost, app.BaseURL()+"/install/save", bytes.NewReader(answer))
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Setup-Token", app.SetupToken(t))

	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("answering the installer: %v", err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("the installer answered the demo with %d:\n%s", response.StatusCode, app.Log())
	}

	app.AwaitTheApplication(t)

	return pageOn(t, app, nil)
}

// becomeTheDemoCustomer signs in to the portal as Lea Hoffmann, whose ticket
// about her VPN connection the demo opened: the administrator gives her the
// portal, and she replaces the password it was given her with.
func (p *page) becomeTheDemoCustomer() {
	p.t.Helper()

	var address string

	p.awaitJSON(`(async () => {
		const lea = (await api('/contacts?q=Lea')).items.find((contact) => contact.name === 'Lea Hoffmann');
		await api('/contacts/' + lea.id + '/portal-access', { method: 'PUT',
			body: JSON.stringify({ password: 'initial-password-1' }) });
		return lea.email;
	})()`, &address)

	p.enterThePortalAs(address)
}

// afternoon names a zone in which it is early afternoon right now.
//
// The sky behind the screens is the time of day, and the times the demo's
// tickets carry are read in the installation's zone: taken in Europe at one in
// the morning, every ticket would have been opened in the night. The fixed
// offsets of the tz database cover every hour, so whenever this runs there is
// one in which it is an ordinary working afternoon. Their names are POSIX's,
// whose sign is the other way round: Etc/GMT-2 is two hours ahead of UTC.
func afternoon(now time.Time) string {
	offset := 14 - now.UTC().Hour()

	switch {
	case offset == 0:
		return "Etc/GMT"
	case offset > 0:
		return fmt.Sprintf("Etc/GMT-%d", offset)
	default:
		return fmt.Sprintf("Etc/GMT+%d", -offset)
	}
}

// chooseTheme sets the appearance the way My account's profile does: chosen,
// then saved with the card. Left on its default it follows the time of day,
// which at night is dark - dark before a choice of dark has been kept, so this
// waits for the choice to be kept rather than for its colour.
func (p *page) chooseTheme(theme string) {
	p.t.Helper()

	p.run("choose "+theme, p.chooseOption("#theme-picker", theme), saveTheAppearance())
	p.waitEvaluates("the appearance "+theme+" kept and shown", fmt.Sprintf(`String(
		document.documentElement.dataset.themePreference === %[1]q &&
		document.documentElement.dataset.theme === window.qubitDeskTheme.resolve(%[1]q))`, theme), "true")
}

// saveTheAppearance saves the card the appearance and the language are chosen
// on, from wherever the page stands: the cases that change either do so on the
// way to something else, and the card itself is walked by
// TestTheAppearanceAndTheLanguageAreChosenOnMyAccountsProfile.
func saveTheAppearance() chromedp.Action {
	return chromedp.Evaluate(`document.querySelector('#appearance-card').requestSubmit()`, nil)
}

// showView opens a screen from its tab and waits for it to be drawn.
func (p *page) showView(view string) {
	p.t.Helper()

	p.run("open "+view, p.openScreen(view))
	p.waitShown("#view-" + view)
	p.settled()
}

// showTabOf presses the tab of the screen an element is on, as somebody looking
// for it would. The tab is read off the page rather than named here, so a card
// moved to another tab takes this with it.
func (p *page) showTabOf(selector string) {
	p.t.Helper()

	var tab string

	p.run("find the tab of "+selector, chromedp.Evaluate(fmt.Sprintf(`
		(() => {
			const panel = document.querySelector(%q)?.closest('[role="tabpanel"]');
			return panel ? '#' + panel.getAttribute('aria-labelledby') : '';
		})()`, selector), &tab))

	if tab == "" {
		p.t.Fatalf("%s is on no tab of a screen", selector)
	}

	p.run("open the tab of "+selector, p.click(tab))
}

// still waits for the screen to stop changing - nothing loading, no toast, no
// pointer over a control and no control focused - and puts it at the top, where
// the bar does not cover anything below it.
func (p *page) still() {
	p.t.Helper()

	p.atRest()
	p.waitFor("the toasts to go", func() bool { return p.count("#toast > *") == 0 })
	p.run("put the pointer away",
		chromedp.Evaluate(`document.activeElement?.blur(); window.scrollTo(0, 0)`, nil),
		chromedp.MouseEvent(input.MouseMoved, 1, 1))

	// The charts and the bar's highlight ease into place.
	time.Sleep(700 * time.Millisecond)
}

// shoot saves what the window shows as name.png in into.
func (p *page) shoot(into, name string) {
	p.t.Helper()

	p.still()

	var picture []byte

	p.run("photograph "+name, chromedp.CaptureScreenshot(&picture))
	keep(p.t, into, name, picture)
}

// shootAt saves what the window shows as name.png in into, scrolled so the
// element the selector finds stands under the bar - still puts the page at its
// top, which is not always where the picture is. The page's own scroll padding
// keeps the element clear of the bar.
func (p *page) shootAt(into, name, selector string) {
	p.t.Helper()

	p.still()
	p.run("bring "+selector+" under the bar", chromedp.Evaluate(fmt.Sprintf(
		`document.querySelector(%q).scrollIntoView({block: 'start'})`, selector), nil))
	time.Sleep(300 * time.Millisecond)

	var picture []byte

	p.run("photograph "+name, chromedp.CaptureScreenshot(&picture))
	keep(p.t, into, name, picture)
}

// shootCard saves one card as name.png in into, with a margin of the page around
// it, and without the parts of it that hide names, every one a selector finds: a
// ticket's conversation is the picture, and the form to write in it, its history
// and its links would make it three times as tall.
func (p *page) shootCard(into, name, card string, hide ...string) {
	p.t.Helper()

	for _, part := range hide {
		p.run("put away "+part, chromedp.Evaluate(fmt.Sprintf(
			`document.querySelectorAll(%q).forEach((each) => { each.style.display = 'none'; })`, part), nil))
	}

	p.still()

	var picture []byte

	p.run("photograph "+name, photograph(card, &picture))
	keep(p.t, into, name, picture)

	for _, part := range hide {
		p.run("bring back "+part, chromedp.Evaluate(fmt.Sprintf(
			`document.querySelectorAll(%q).forEach((each) => { each.style.display = ''; })`, part), nil))
	}
}

// photographTheInstaller saves the screen a new installation opens on, in the
// zone the other pictures are taken in, so its sky is the afternoon's too.
func photographTheInstaller(t *testing.T, into, zone string) {
	t.Helper()

	app := harness.StartUnconfigured(t)

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), launch(t, "en-US")...)
	defer cancelAlloc()

	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()

	ctx, cancelTimeout := context.WithTimeout(ctx, 90*time.Second)
	defer cancelTimeout()

	var picture []byte

	// The window rather than the form alone, for the sky behind it: the sky is
	// fixed to the window, and a picture of the whole page would stretch it.
	if err := chromedp.Run(ctx,
		emulation.SetTimezoneOverride(zone),
		chromedp.EmulateViewport(1040, 760),
		chromedp.Navigate(app.BaseURL()),
		chromedp.WaitVisible("#heading", chromedp.ByID),
		chromedp.Sleep(time.Second),
		chromedp.CaptureScreenshot(&picture),
	); err != nil {
		t.Fatalf("photographing the installer: %v", err)
	}

	keep(t, into, "installer", picture)
}

// photograph captures the element the selector finds, with a margin of the page
// around it. A window it reaches past the end of is made as tall as that first:
// the sky is as tall as the window, and ended in the middle of the picture.
func photograph(selector string, picture *[]byte) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		const margin = 16

		var box struct{ X, Y, Width, Height, Across, Down float64 }

		measure := chromedp.Evaluate(fmt.Sprintf(`(() => {
			scrollTo({top: 0, left: 0, behavior: 'instant'});
			const r = document.querySelector(%q).getBoundingClientRect();
			return {X: r.left, Y: r.top, Width: r.width, Height: r.height, Across: innerWidth, Down: innerHeight};
		})()`, selector), &box)

		if err := measure.Do(ctx); err != nil {
			return err
		}

		if reach := box.Y + box.Height + margin; reach > box.Down {
			across, down := int64(box.Across), int64(box.Down)

			if err := (chromedp.Tasks{
				chromedp.EmulateViewport(across, int64(reach)+1), chromedp.Sleep(time.Second), measure,
			}).Do(ctx); err != nil {
				return err
			}

			defer func() { _ = chromedp.EmulateViewport(across, down).Do(ctx) }()
		}

		shot, err := cdppage.CaptureScreenshot().
			WithClip(&cdppage.Viewport{
				X: box.X - margin, Y: box.Y - margin,
				Width: box.Width + 2*margin, Height: box.Height + 2*margin,
				Scale: 1,
			}).Do(ctx)
		*picture = shot

		return err
	})
}

// keep writes a picture.
func keep(t *testing.T, into, name string, picture []byte) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(into, name+".png"), picture, 0o644); err != nil {
		t.Fatalf("cannot write %s: %v", name, err)
	}

	t.Logf("%s.png: %d KB", name, len(picture)/1024)
}

// theInstallation is what the built-in administrator settles before the
// pictures are taken: the zone, and a provider to sign in through, so the
// sign-in screen offers one.
const theInstallation = `(async () => {
	const put = (path, body) => api(path, {method: 'PUT', body: JSON.stringify(body)});
	await put('/settings/timezone', {timezone: %s});
	await put('/settings/openid', {enabled: true, issuer: %s, clientId: %s, clientSecret: %s, label: ''});
	return true;
})()`
