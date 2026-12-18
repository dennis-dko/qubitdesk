//go:build browser

package browser

import (
	"strconv"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// The outgoing server is set up on its card beside the mailboxes: tried at a
// press, which signs in and sends nothing, and kept when the card is saved -
// its password never shown again, the card saying only that one is kept.
func TestTheOutgoingServerIsSetUpAndTriedOnItsCard(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#mailserver-card", chromedp.ByID))
	p.run("fill in the server",
		chromedp.SetValue(`#form-mailserver [name="host"]`, "127.0.0.1", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailserver [name="port"]`, strconv.Itoa(smtp.Port), chromedp.ByQuery),
		chromedp.SetValue(`#form-mailserver [name="security"]`, "none", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="username"]`, "desk@example.com", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="password"]`, "desk-password", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="from"]`, "desk@example.com", chromedp.ByQuery))

	p.run("check it", p.click("#mailserver-check"))
	p.waitForText("#toast", "Signed in: the server takes mail from that address.")

	p.run("keep it", p.click("#mailserver-submit"))
	p.waitForText("#toast", "Outgoing mail saved")

	var drawn bool

	p.awaitJSON(`refreshAll().then(() => true)`, &drawn)

	var card struct {
		Host        string `json:"host"`
		Password    string `json:"password"`
		Placeholder string `json:"placeholder"`
		From        string `json:"from"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const form = document.querySelector('#form-mailserver');
		return {
			host: form.elements.host.value,
			password: form.elements.password.value,
			placeholder: form.elements.password.placeholder,
			from: form.elements.from.value,
		};
	})())`, &card)

	if card.Host != "127.0.0.1" || card.From != "desk@example.com" {
		t.Errorf("drawn again, the card holds %+v; want the server as it was saved", card)
	}

	if card.Password != "" || card.Placeholder != "kept unless typed again" {
		t.Errorf("drawn again, the card's password reads %q beside %q; want it empty, saying one is kept",
			card.Password, card.Placeholder)
	}

	if sent := smtp.Received(); len(sent) != 0 {
		t.Errorf("setting the server up sent %d messages, want none", len(sent))
	}
}
