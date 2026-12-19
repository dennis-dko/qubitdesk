//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// imapForTheApplication starts an IMAP server in memory on the loopback address,
// in the clear, holding the messages given in desk@example.com's inbox - one
// about a printer where none are given - for the application under test to
// sign in to; it answers the port.
func imapForTheApplication(t *testing.T, messages ...string) int {
	t.Helper()

	memory := imapmemserver.New()
	user := imapmemserver.NewUser("desk@example.com", "desk-password")

	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}

	if len(messages) == 0 {
		messages = []string{"From: carl@example.com\r\nTo: desk@example.com\r\nSubject: Printer\r\n\r\nIt jams.\r\n"}
	}

	for _, message := range messages {
		if _, err := user.Append("INBOX", bytes.NewReader([]byte(message)), &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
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

// A mailbox is set up, tried, changed and deleted over HTTP by whoever may set
// communication up: its password is never handed out, trying it signs in to the
// mailbox and counts its messages, a wrong password and the clear on another
// machine are refused, and nobody else may touch it.
func TestAMailboxIsSetUpAndTriedOverHTTP(t *testing.T) {
	t.Parallel()

	port := imapForTheApplication(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Wera", "wera@example.com")
	desk := theDesk(t, admin)

	body := map[string]any{
		"name": "Support", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": desk,
	}

	var made map[string]any

	admin.must(admin.api(http.MethodPost, "/mail-accounts", body), http.StatusCreated).Data(t, &made)

	if _, handedOut := made["password"]; handedOut || made["passwordSet"] != true || made["folder"] != "INBOX" {
		t.Errorf("the mailbox reads back as %v; want no password, one set, and the inbox read", made)
	}

	id := uint(made["id"].(float64))

	var checked struct {
		Messages uint32 `json:"messages"`
	}

	// GoFr answers a POST with 201, a try that keeps nothing included.
	admin.must(admin.api(http.MethodPost, "/mail-accounts/check", map[string]any{"id": id}),
		http.StatusCreated, http.StatusOK).Data(t, &checked)

	if checked.Messages != 1 {
		t.Errorf("trying the mailbox counted %d messages, want the one in its inbox", checked.Messages)
	}

	for name, tc := range map[string]struct {
		body map[string]any
		code string
	}{
		"a wrong password":             {map[string]any{"id": id, "password": "guessed"}, "mailSignInRefused"},
		"the clear on another machine": {map[string]any{"id": id, "host": "imap.example.com"}, "mailPlainNotLocal"},
	} {
		got := admin.api(http.MethodPost, "/mail-accounts/check", tc.body)
		if got.Status != http.StatusBadRequest || errorCode(t, got) != tc.code {
			t.Errorf("trying %s answered %d %s, want 400 %s", name, got.Status, got.Body, tc.code)
		}
	}

	path := "/mail-accounts/" + strconv.FormatUint(uint64(id), 10)

	var changed map[string]any

	admin.must(admin.api(http.MethodPut, path, map[string]any{"name": "Support desk"}), http.StatusOK).Data(t, &changed)

	if changed["name"] != "Support desk" || changed["passwordSet"] != true {
		t.Errorf("after the rename the mailbox reads %v; want its new name and its password kept", changed)
	}

	listed := admin.must(admin.api(http.MethodGet, "/mail-accounts", nil), http.StatusOK)
	if strings.Contains(string(listed.Body), "desk-password") {
		t.Errorf("the list of mailboxes hands out a password: %s", listed.Body)
	}

	if got := agent.api(http.MethodGet, "/mail-accounts", nil); got.Status != http.StatusForbidden {
		t.Errorf("an agent read the mailboxes with %d, want 403", got.Status)
	}

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusNoContent, http.StatusOK)

	var left struct {
		Items []json.RawMessage `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/mail-accounts", nil), http.StatusOK).Data(t, &left)

	if len(left.Items) != 0 {
		t.Errorf("after deleting it %d mailboxes are left", len(left.Items))
	}
}

// Reading a mailbox writes what arrived into the tickets, over HTTP and on
// every database: a message opens a ticket for the contact it came from, a
// reply to it lands in that ticket, a sender nobody knew is made a contact at
// the organisation their domain names, and a second reading finds nothing new.
func TestReadingAMailboxWritesWhatArrivedIntoTheTickets(t *testing.T) {
	t.Parallel()

	port := imapForTheApplication(t,
		"From: Carl <carl@example.com>\r\nTo: desk@example.com\r\nSubject: Printer jams\r\n"+
			"Message-ID: <m1@example.com>\r\n\r\nIt jams on every page.\r\n",
		"From: Carl <CARL@example.com>\r\nTo: desk@example.com\r\nSubject: Re: Printer jams\r\n"+
			"Message-ID: <m2@example.com>\r\nIn-Reply-To: <m1@example.com>\r\n\r\nStill jamming.\r\n",
		"From: Dora Diaz <dora@globex.example>\r\nTo: desk@example.com\r\nSubject: Badge reader\r\n"+
			"Message-ID: <m3@globex.example>\r\n\r\nThe badge reader is dead.\r\n")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl", "email": "carl@example.com",
	}), http.StatusCreated, http.StatusOK)

	admin.must(admin.api(http.MethodPost, "/organisations", map[string]any{
		"name": "Globex", "domains": []string{"globex.example"},
	}), http.StatusCreated)

	var made struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts", map[string]any{
		"name": "Support", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": desk,
	}), http.StatusCreated).Data(t, &made)

	path := "/mail-accounts/" + strconv.FormatUint(uint64(made.ID), 10)

	var reading struct {
		Opened   int      `json:"opened"`
		Answered int      `json:"answered"`
		Failed   []string `json:"failed"`
	}

	admin.must(admin.api(http.MethodPost, path+"/read", nil), http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 2 || reading.Answered != 1 || len(reading.Failed) != 0 {
		t.Errorf("the reading did %+v; want two tickets opened and the reply landed in the first", reading)
	}

	var contacts struct {
		Items []contactResponse `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/contacts?q=dora", nil), http.StatusOK).Data(t, &contacts)

	if len(contacts.Items) != 1 || contacts.Items[0].Name != "Dora Diaz" ||
		contacts.Items[0].Email != "dora@globex.example" || contacts.Items[0].OrganisationName != "Globex" {
		t.Errorf("the contacts found by Dora's name are %+v; want her, made at Globex", contacts.Items)
	}

	var page struct {
		Items []struct {
			ID          uint   `json:"id"`
			Title       string `json:"title"`
			ContactName string `json:"contactName"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/tickets?text=jamming", nil), http.StatusOK).Data(t, &page)

	if len(page.Items) != 1 || page.Items[0].Title != "Printer jams" || page.Items[0].ContactName != "Carl" {
		t.Errorf("the tickets saying the reply's words are %+v; want the printer's ticket, for Carl", page.Items)
	}

	admin.must(admin.api(http.MethodPost, path+"/read", nil), http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 0 || reading.Answered != 0 {
		t.Errorf("a second reading did %+v; want nothing new", reading)
	}

	var mailbox struct {
		LastFetchAt *string `json:"lastFetchAt"`
		LastError   string  `json:"lastError"`
	}

	admin.must(admin.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &mailbox)

	if mailbox.LastFetchAt == nil || mailbox.LastError != "" {
		t.Errorf("after the readings the mailbox reads %+v; want when it was read and nothing failed", mailbox)
	}
}

// A message a reading could not take in is read again once what refused it is
// put right, over a real IMAP server and on every database: a mailbox whose
// queue was retired leaves its message flagged, and with the queue offered
// again reading again opens its ticket - and a second time finds nothing.
func TestReadingAgainTakesInWhatAReadingRefused(t *testing.T) {
	t.Parallel()

	port := imapForTheApplication(t,
		"From: Carl <carl@example.com>\r\nTo: someone@example.com\r\nSubject: Printer jams\r\n"+
			"Message-ID: <r1@example.com>\r\n\r\nIt jams on every page.\r\n")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var queue struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Printers"}),
		http.StatusCreated).Data(t, &queue)

	var made struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts", map[string]any{
		"name": "Printers", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": queue.ID,
	}), http.StatusCreated).Data(t, &made)

	queuePath := "/queues/" + strconv.FormatUint(uint64(queue.ID), 10)
	mailbox := "/mail-accounts/" + strconv.FormatUint(uint64(made.ID), 10)

	admin.must(admin.api(http.MethodPut, queuePath, map[string]any{"valid": false}), http.StatusOK)

	var reading struct {
		Opened int      `json:"opened"`
		Failed []string `json:"failed"`
	}

	admin.must(admin.api(http.MethodPost, mailbox+"/read", nil), http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 0 || len(reading.Failed) != 1 {
		t.Fatalf("reading into a retired queue did %+v; want the message refused", reading)
	}

	admin.must(admin.api(http.MethodPut, queuePath, map[string]any{"valid": true}), http.StatusOK)

	admin.must(admin.api(http.MethodPost, mailbox+"/reread", nil), http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 1 || len(reading.Failed) != 0 {
		t.Errorf("reading again with the queue offered did %+v; want the ticket opened", reading)
	}

	admin.must(admin.api(http.MethodPost, mailbox+"/reread", nil), http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 0 || len(reading.Failed) != 0 {
		t.Errorf("reading again a second time did %+v; want nothing left to read", reading)
	}
}
