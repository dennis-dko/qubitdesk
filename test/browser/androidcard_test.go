//go:build browser

package browser

import (
	"context"
	"testing"

	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/selfupdate"
	"github.com/dennis-dko/qubitdesk/internal/support/qrcode"
)

// The card on My account offers the Android app and nothing else: a code for a
// phone's camera that downloads it, and the release it comes from. The suite's
// instance runs no release, so both lead to the newest release's page - which is
// where a build from source is sent.
func TestTheInstallCardOffersTheAndroidAppAsACode(t *testing.T) {
	t.Parallel()

	page, _ := selfupdate.AndroidApp("dev")

	p := open(t)
	p.readyWorker()

	p.run("open my account", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="apps"]`),
		chromedp.WaitVisible("#install-card", chromedp.ByID))
	p.waitShown("#install-qr")

	if want, err := qrcode.SVGDataURI(page); err != nil || p.attr("#install-qr", "src") != want {
		t.Errorf("the code on the card is not the code of %s", page)
	}

	if href := p.attr("#install-android-link", "href"); href != page {
		t.Errorf("the card's link leads to %q, want %q", href, page)
	}

	// Installing the page in the browser is no longer offered here, nor its
	// address as a code: the card is about the Android app.
	var left []string

	p.awaitJSON(`Promise.resolve(['#install-now', '#install-manual', '#install-phone', '#install-address']
		.filter((selector) => document.querySelector(selector)))`, &left)

	if len(left) != 0 {
		t.Errorf("the card still holds %v, which offered installing the page in the browser", left)
	}
}

// Inside the Android app the card is not there, nor the help's way to it: it offers the app
// being used.
func TestTheInstallCardIsNotInTheAndroidApp(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("load the page as the app shows it", chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := cdppage.AddScriptToEvaluateOnNewDocument(`window.QubitDeskFiles = {};`).Do(ctx)

		return err
	}), chromedp.Reload())
	p.settled()
	p.showView("settings")

	// The card stands alone on its tab, so the tab goes with it. Asked of the card
	// itself as well, so that its not being there is the card's doing rather than
	// the tab's.
	var state struct {
		Hidden bool `json:"hidden"`
		Tab    bool `json:"tab"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const card = document.querySelector('#install-card');
		const panel = card.closest('[role="tabpanel"]');
		const tab = panel && document.getElementById(panel.getAttribute('aria-labelledby'));
		return { hidden: card.hidden, tab: Boolean(tab) && tab.getBoundingClientRect().width > 0 };
	})())`, &state)

	if !state.Hidden || state.Tab {
		t.Errorf("inside the Android app the card is put away %v and its tab offered %v, want the card away and no tab",
			state.Hidden, state.Tab)
	}

	p.showView("welcome")
	p.waitEvaluates("the groups of the help inside the app",
		`[...document.querySelectorAll('#help-groups h3')].map((group) => group.textContent).join(', ')`, "Community, Manuals, Tips")
}
