//go:build browser

package browser

import (
	"strconv"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/imaptest"
	"github.com/dennis-dko/qubitdesk/test/oidctest"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// signedInProfile sets up a sign-in profile called Provider for provider and
// signs in at the provider through it on its card, leaving the communication
// screen open.
func (p *page) signedInProfile(provider *oidctest.Provider) {
	p.t.Helper()

	p.makeThroughTheAPI(`await send('/mail-oauth-profiles', {
		name: 'Provider', authUrl: '` + provider.URL + `/authorize', tokenUrl: '` + provider.URL + `/token',
		clientId: '` + oidctest.ClientID + `', clientSecret: '` + oidctest.ClientSecret + `',
		scope: 'mail offline_access',
	});`)

	p.run("open the communication", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#mailoauth-card", chromedp.ByID))
	p.run("sign in at the provider", p.click(`#table-mailoauth tbody button[data-action="authorize"]`))
	p.waitForText("#toast", "Signed in at the provider through Provider.")
}

// A mailbox at a provider that takes no password is set up on its card to sign
// in through a sign-in profile: choosing the profile puts the password away,
// and the mailbox is tried and kept with the access token the profile gets.
// Corrected, it shows the profile it signs in through, and choosing its
// password again brings the field back.
func TestAMailboxIsSetUpToSignInThroughAProfileOnItsCard(t *testing.T) {
	t.Parallel()

	provider := oidctest.Start(t)
	port := imaptest.Start(t, imaptest.XOAuth2(provider.GaveAccess), imaptest.Holding([]byte(
		"From: Carl <carl@example.com>\r\nTo: desk@example.com\r\nSubject: Printer jams\r\n\r\nIt jams.\r\n"))).Port

	p := open(t)
	p.readyAdmin()
	p.signedInProfile(provider)

	p.run("start a mailbox", chromedp.WaitVisible("#mailbox-card", chromedp.ByID), p.startCreating("mailbox"))

	if !p.visible(`#form-mailbox [name="password"]`) {
		t.Error("a new mailbox does not ask for its password")
	}

	p.run("fill in the mailbox",
		chromedp.SendKeys(`#form-mailbox [name="name"]`, "Provider mail", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailbox [name="host"]`, "127.0.0.1", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailbox [name="port"]`, strconv.Itoa(port), chromedp.ByQuery),
		chromedp.SetValue(`#form-mailbox [name="security"]`, "none", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailbox [name="username"]`, "desk@example.com", chromedp.ByQuery),
		p.chooseOptionByText(`#form-mailbox [name="queueId"]`, "Service Desk"),
		p.chooseOptionByText(`#form-mailbox [name="oauthProfileId"]`, "Provider"))
	p.waitGone(`#form-mailbox [name="password"]`)

	p.run("check it", p.click("#mailbox-check"))
	p.waitForText("#toast", "Signed in: 1 messages in the folder.")

	p.run("keep it", p.click("#mailbox-submit"))
	p.waitForText("#toast", "Mailbox set up")
	p.waitForText("#table-mailbox tbody", "Provider mail")

	p.run("correct it", p.click(`#table-mailbox tbody button[data-action="edit"]`))
	p.waitShown(`#form-mailbox [name="oauthProfileId"]`)

	if chosen := p.value(`#form-mailbox [name="oauthProfileId"]`); chosen == "" || p.visible(`#form-mailbox [name="password"]`) {
		t.Errorf("correcting the mailbox shows the choice %q and the password; want the profile and no password", chosen)
	}

	p.run("choose its password again", chromedp.SetValue(`#form-mailbox [name="oauthProfileId"]`, "", chromedp.ByQuery))
	p.waitShown(`#form-mailbox [name="password"]`)
}

// The outgoing server at a provider that takes no password is set up on its
// card to sign in through a sign-in profile: choosing the profile puts the
// password away, and the server is tried and kept with the access token the
// profile gets. Drawn again, the card shows the profile it signs in through.
func TestTheOutgoingServerIsSetUpToSignInThroughAProfileOnItsCard(t *testing.T) {
	t.Parallel()

	provider := oidctest.Start(t)
	smtp := smtptest.Start(t, "desk@example.com", "desk-password", smtptest.XOAuth2(provider.GaveAccess))

	p := open(t)
	p.readyAdmin()
	p.signedInProfile(provider)

	p.run("fill in the server", chromedp.WaitVisible("#form-mailserver", chromedp.ByID),
		chromedp.SetValue(`#form-mailserver [name="host"]`, "127.0.0.1", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailserver [name="port"]`, strconv.Itoa(smtp.Port), chromedp.ByQuery),
		chromedp.SetValue(`#form-mailserver [name="security"]`, "none", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="username"]`, "desk@example.com", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="from"]`, "desk@example.com", chromedp.ByQuery),
		p.chooseOptionByText(`#form-mailserver [name="oauthProfileId"]`, "Provider"))
	p.waitGone(`#form-mailserver [name="password"]`)

	p.run("check it", p.click("#mailserver-check"))
	p.waitForText("#toast", "Signed in: the server takes mail from that address.")

	p.run("keep it", p.click("#mailserver-submit"))
	p.waitForText("#toast", "Outgoing mail saved")

	p.reload()
	p.run("open the communication again", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#form-mailserver", chromedp.ByID))
	p.waitForValue(`#form-mailserver [name="host"]`)

	if chosen := p.value(`#form-mailserver [name="oauthProfileId"]`); chosen == "" || p.visible(`#form-mailserver [name="password"]`) {
		t.Errorf("the card drawn again shows the choice %q and the password; want the profile and no password", chosen)
	}
}
