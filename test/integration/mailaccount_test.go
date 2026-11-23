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
// in the clear, holding one message in desk@example.com's inbox, for the
// application under test to sign in to; it answers the port.
func imapForTheApplication(t *testing.T) int {
	t.Helper()

	memory := imapmemserver.New()
	user := imapmemserver.NewUser("desk@example.com", "desk-password")

	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}

	message := []byte("From: carl@example.com\r\nTo: desk@example.com\r\nSubject: Printer\r\n\r\nIt jams.\r\n")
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
