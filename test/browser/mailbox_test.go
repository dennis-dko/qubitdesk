//go:build browser

package browser

import (
	"bytes"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// mailboxOnLoopback starts an IMAP server in memory on the loopback address,
// in the clear, with one message from Carl in desk@example.com's inbox, for the
// application under test to read; it answers the port.
func mailboxOnLoopback(t *testing.T) int {
	t.Helper()

	memory := imapmemserver.New()
	user := imapmemserver.NewUser("desk@example.com", "desk-password")

	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}

	message := []byte("From: Carl <carl@example.com>\r\nTo: desk@example.com\r\nSubject: Scanner offline\r\n" +
		"Message-ID: <scan1@example.com>\r\n\r\nThe scanner on the second floor is offline.\r\n")
	if _, err := user.Append("INBOX", bytes.NewReader(message), &imap.AppendOptions{}); err != nil {
		t.Fatal(err)
	}

	memory.AddUser(user)

	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memory.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}},
		InsecureAuth: true,
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })

	return listener.Addr().(*net.TCPAddr).Port
}

// A mailbox is set up on the communication screen, checked before it is kept,
// and read at once: its message opens a ticket, whose article names who wrote
// it. Corrected without a password it keeps the one it has; corrected with a
// wrong one, its reading fails, and its row says so at once.
func TestAMailboxIsSetUpCheckedAndReadOnItsCard(t *testing.T) {
	t.Parallel()

	port := mailboxOnLoopback(t)

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#mailbox-card", chromedp.ByID), p.startCreating("mailbox"))
	p.run("fill in the mailbox",
		chromedp.SendKeys(`#form-mailbox [name="name"]`, "Support", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailbox [name="host"]`, "127.0.0.1", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailbox [name="port"]`, strconv.Itoa(port), chromedp.ByQuery),
		chromedp.SetValue(`#form-mailbox [name="security"]`, "none", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailbox [name="username"]`, "desk@example.com", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailbox [name="password"]`, "desk-password", chromedp.ByQuery))
	p.run("choose the desk", p.chooseOptionByText(`#form-mailbox [name="queueId"]`, "Service Desk"))

	p.run("check it", p.click("#mailbox-check"))
	p.waitForText("#toast", "Signed in: 1 messages in the folder.")

	p.run("keep it", p.click("#mailbox-submit"))
	p.waitForText("#toast", "Mailbox set up")
	p.waitForText("#table-mailbox tbody", "desk@example.com · 127.0.0.1:"+strconv.Itoa(port))

	p.run("read it now", p.click(`#table-mailbox tbody button[data-action="read"]`))
	p.waitForText("#toast", "1 ticket(s) opened, 0 answer(s) written.")

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.waitForText("#table-tickets tbody", "Scanner offline")
	p.run("open the scanner's ticket", chromedp.Evaluate(`[...document.querySelectorAll('#table-tickets tbody tr')]
		.find((row) => row.textContent.includes('Scanner offline')).querySelector('button.link').click()`, nil),
		chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-articles", "Carl <carl@example.com>")
	p.waitForText("#ticket-articles", "email")

	p.run("go back to the mailboxes", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#mailbox-card", chromedp.ByID))
	p.run("rename it", p.click(`#table-mailbox tbody button[data-action="edit"]`),
		chromedp.SetValue(`#form-mailbox [name="name"]`, "Support desk", chromedp.ByQuery),
		p.click("#mailbox-submit"))
	p.waitForText("#toast", "Mailbox saved")
	p.waitForText("#table-mailbox tbody", "Support desk")

	p.run("read it again", p.click(`#table-mailbox tbody button[data-action="read"]`))
	p.waitForText("#toast", "0 ticket(s) opened, 0 answer(s) written.")

	// Reading again what failed answers as a reading does, so the request is
	// what tells the two apart.
	p.run("watch what the page asks", chromedp.Evaluate(`(() => {
		window.askedFor = [];
		const fetched = window.fetch;
		window.fetch = (...args) => { window.askedFor.push(String(args[0])); return fetched(...args); };
	})()`, nil))
	p.run("read again what failed", p.click(`#table-mailbox tbody button[data-action="reread"]`))

	asked := func() []string {
		var paths []string

		p.evalJSON(`JSON.stringify(window.askedFor)`, &paths)

		return paths
	}

	for deadline := time.Now().Add(waitPatience); !slices.ContainsFunc(asked(), func(path string) bool {
		return strings.HasSuffix(path, "/reread")
	}); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("reading again what failed asked for %v; want the mailbox's reread", asked())
		}
	}

	p.run("give it a wrong password", p.click(`#table-mailbox tbody button[data-action="edit"]`),
		chromedp.SendKeys(`#form-mailbox [name="password"]`, "guessed", chromedp.ByQuery),
		p.click("#mailbox-submit"))
	p.waitForText("#toast", "Mailbox saved")
	// The saved row reads as it did, so nothing on screen says the list has been
	// drawn again; pressing a row the drawing is about to replace pressed nothing.
	p.atRest()

	p.run("read it with the wrong one", p.click(`#table-mailbox tbody button[data-action="read"]`))
	p.waitForText("#toast", "refused the sign-in")
	p.waitForText("#table-mailbox tbody", "failed")
	p.waitForText("#table-mailbox tbody", "Technical details")
}
