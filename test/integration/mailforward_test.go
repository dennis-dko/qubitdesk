//go:build integration

package integration

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// A picture that arrived within a customer's message stands in the text of their article,
// and a forward takes it along: its message shows it where its own text does, and brings
// the log that came with it as a file - both of them read from where they are kept, because
// nobody sent them again.
func TestAPictureThatArrivedByMailIsForwarded(t *testing.T) {
	t.Parallel()

	const (
		picture = "\x89PNG\r\n\x1a\n and what follows"
		page    = `<p>See <img src="cid:jam@page" alt="the jam">.</p>`
		passed  = `<p>Can you have a look?</p>` + page
	)

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")
	imap := imapForTheApplication(t, strings.Join([]string{
		"From: Carl <carl@example.com>", "To: desk@example.com", "Subject: Printer jams", "Message-ID: <p1@example.com>",
		"Content-Type: multipart/mixed; boundary=m", "",
		"--m", "Content-Type: multipart/related; boundary=r", "",
		"--r", "Content-Type: text/html", "", page,
		"--r", "Content-Type: image/png; name=jam.png", "Content-ID: <jam@page>", "Content-Transfer-Encoding: base64", "",
		base64.StdEncoding.EncodeToString([]byte(picture)), "--r--",
		"--m", "Content-Type: text/plain; name=jam.log", "Content-Disposition: attachment", "", "page 3", "--m--",
	}, "\r\n"))

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	admin.must(admin.api(http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}), http.StatusOK)

	var account, forward struct {
		ID       uint   `json:"id"`
		BodyHTML string `json:"bodyHtml"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts", map[string]any{
		"name": "Support", "host": "127.0.0.1", "port": imap, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": theDesk(t, admin), "active": false,
	}), http.StatusCreated).Data(t, &account)
	admin.must(admin.api(http.MethodPost, path("/mail-accounts/", account.ID, "/read"), nil), http.StatusCreated, http.StatusOK)

	var tickets listOf[ticketResponse]

	admin.must(admin.api(http.MethodGet, "/tickets", nil), http.StatusOK).Data(t, &tickets)

	if len(tickets.Items) != 1 {
		t.Fatalf("the message opened %d tickets, want one", len(tickets.Items))
	}

	articles := ticketPath(tickets.Items[0].ID, "articles")

	var written listOf[struct {
		ID          uint                 `json:"id"`
		BodyHTML    string               `json:"bodyHtml"`
		Attachments []attachmentResponse `json:"attachments"`
	}]

	admin.must(admin.api(http.MethodGet, articles, nil), http.StatusOK).Data(t, &written)

	if len(written.Items) != 1 || written.Items[0].BodyHTML != page {
		t.Fatalf("the ticket says %+v, want %q", written.Items, page)
	}

	arrived := written.Items[0]

	ids := map[string]string{}
	for _, file := range arrived.Attachments {
		ids[file.Filename] = file.ContentID
	}

	if len(ids) != 2 || ids["jam.png"] != "jam@page" || ids["jam.log"] != "" {
		t.Errorf("the ticket holds the files %q; want the picture under its id and the log beside the text", ids)
	}

	admin.must(admin.api(http.MethodPost, articles, map[string]any{
		"channel": "email", "to": "vendor@example.com", "bodyHtml": passed, "forwards": arrived.ID,
	}), http.StatusCreated).Data(t, &forward)

	if forward.BodyHTML != passed {
		t.Errorf("the forward says %q, want %q", forward.BodyHTML, passed)
	}

	read := mailbox.Parse(smtp.WaitFor(t, 1, 90*time.Second)[0].Data)
	brought := map[string]string{}

	for _, file := range read.Files {
		brought[file.Name] = file.ContentID + ": " + string(file.Content)
	}

	if read.BodyHTML != passed || len(brought) != 2 || brought["jam.png"] != "jam@page: "+picture || brought["jam.log"] != ": page 3" {
		t.Errorf("the vendor reads %q with %q; want the forward's text with its picture, and the log", read.BodyHTML, brought)
	}
}
