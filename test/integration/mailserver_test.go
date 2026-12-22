//go:build integration

package integration

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// The server mail goes out through is set up and tried over HTTP by whoever
// may set communication up: its password is never handed out and is kept when
// the card is saved without one, trying it signs in and sends nothing, a wrong
// password and the clear on another machine are refused, and nobody else may
// read it or touch it.
func TestTheOutgoingServerIsSetUpAndTriedOverHTTP(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Wera", "wera@example.com")

	var none map[string]any

	admin.must(admin.api(http.MethodGet, "/mail-server", nil), http.StatusOK).Data(t, &none)

	if none["host"] != "" || none["passwordSet"] != false {
		t.Errorf("a new installation's outgoing server reads %v; want no host and no password", none)
	}

	body := map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}
	with := func(key string, value any) map[string]any {
		changed := maps.Clone(body)
		changed[key] = value

		return changed
	}

	var kept map[string]any

	admin.must(admin.api(http.MethodPut, "/mail-server", body), http.StatusOK).Data(t, &kept)

	if _, handedOut := kept["password"]; handedOut || kept["passwordSet"] != true || kept["from"] != "desk@example.com" {
		t.Errorf("the outgoing server reads back as %v; want no password, one kept, and its address", kept)
	}

	admin.must(admin.api(http.MethodPut, "/mail-server", with("password", "")), http.StatusOK).Data(t, &kept)

	if kept["passwordSet"] != true {
		t.Errorf("saved without a password, the outgoing server reads %v; want the stored one kept", kept)
	}

	read := admin.must(admin.api(http.MethodGet, "/mail-server", nil), http.StatusOK)
	if strings.Contains(string(read.Body), "desk-password") {
		t.Errorf("the outgoing server hands out its password: %s", read.Body)
	}

	var checked struct {
		Checked bool `json:"checked"`
	}

	// GoFr answers a POST with 201, a try that keeps nothing included; with no
	// password typed, the stored one is tried.
	admin.must(admin.api(http.MethodPost, "/mail-server/check", with("password", "")),
		http.StatusCreated, http.StatusOK).Data(t, &checked)

	if !checked.Checked {
		t.Error("trying the outgoing server did not say it was signed in to")
	}

	if sent := smtp.Received(); len(sent) != 0 {
		t.Errorf("trying the outgoing server sent %d messages, want none", len(sent))
	}

	for name, tc := range map[string]struct {
		body map[string]any
		code string
	}{
		"a wrong password":             {with("password", "guessed"), "mailSignInRefused"},
		"the clear on another machine": {with("host", "smtp.example.com"), "mailPlainNotLocal"},
	} {
		got := admin.api(http.MethodPost, "/mail-server/check", tc.body)
		if got.Status != http.StatusBadRequest || errorCode(t, got) != tc.code {
			t.Errorf("trying %s answered %d %s, want 400 %s", name, got.Status, got.Body, tc.code)
		}
	}

	for method, route := range map[string]string{
		http.MethodGet: "/mail-server", http.MethodPut: "/mail-server",
	} {
		if got := agent.api(method, route, body); got.Status != http.StatusForbidden {
			t.Errorf("an agent's %s %s answered %d, want 403", method, route, got.Status)
		}
	}
}

// An answer by mail goes out through the outgoing server, from the minute's
// sending rather than the request that wrote it: written, it waits; within the
// minute the server takes it from the address the queue goes out from, for whom
// it is to and blind-copied to, under the ticket's number; and then the article
// reads as sent. /me says mail can go out once a server is set up, which is
// what the article form offers the channel by, and a ticket read on its own
// offers its contact's address, which the form puts in where the customer has
// not written by mail. The file the answer is written with goes in the message,
// as the customer's mail reads it, and so does how the answer is formatted.
func TestAnAnswerByMailGoesOutThroughTheOutgoingServer(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var me struct {
		SendsMail bool `json:"sendsMail"`
	}

	admin.must(admin.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if me.SendsMail {
		t.Error("with no outgoing server set up /me says mail goes out")
	}

	admin.must(admin.api(http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}), http.StatusOK)

	admin.must(admin.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if !me.SendsMail {
		t.Error("with an outgoing server set up /me does not say mail goes out")
	}

	var carl struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl Customer", "email": "carl@example.com",
	}), http.StatusCreated, http.StatusOK).Data(t, &carl)

	var ticket struct {
		ID             uint   `json:"id"`
		Number         string `json:"number"`
		ContactAddress string `json:"contactAddress"`
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer jams", "queueId": desk, "body": "It jams on every page.", "contactId": carl.ID,
	}), http.StatusCreated, http.StatusOK).Data(t, &ticket)

	read := "/tickets/" + strconv.FormatUint(uint64(ticket.ID), 10)
	articles := read + "/articles"

	admin.must(admin.api(http.MethodGet, read, nil), http.StatusOK).Data(t, &ticket)

	if ticket.ContactAddress != "Carl Customer <carl@example.com>" {
		t.Errorf("a ticket for Carl offers an answer by mail to %q", ticket.ContactAddress)
	}

	var written struct {
		ID      uint   `json:"id"`
		Subject string `json:"subject"`
		Sending struct {
			State string `json:"state"`
		} `json:"sending"`
	}

	admin.must(admin.api(http.MethodPost, articles, map[string]any{
		"channel": "email", "bodyHtml": "<p>It is <b>fixed</b>.</p>", "to": ticket.ContactAddress, "bcc": "boss@example.com",
		"attachments": []map[string]any{{"filename": "jam.log", "contentType": "text/plain", "content": []byte("page 3")}},
	}), http.StatusCreated, http.StatusOK).Data(t, &written)

	if written.Sending.State != "waiting" || !strings.Contains(written.Subject, "[Ticket#"+ticket.Number+"]") {
		t.Errorf("written, the answer reads %+v; want it waiting under the ticket's number", written)
	}

	sent := smtp.WaitFor(t, 1, 90*time.Second)[0]

	if sent.From != "desk@example.com" || !slices.Equal(sent.To, []string{"carl@example.com", "boss@example.com"}) {
		t.Errorf("the server took a message from %q for %v; want the desk's address, Carl and the blind copy",
			sent.From, sent.To)
	}

	if message := string(sent.Data); !strings.Contains(message, "It is fixed.") ||
		!strings.Contains(message, "Ticket#"+ticket.Number) || strings.Contains(message, "boss@example.com") {
		t.Errorf("the message taken reads:\n%s\nwant the answer under the ticket's number and no blind copy", message)
	}

	if read := mailbox.Parse(sent.Data); len(read.Files) != 1 || read.Files[0].Name != "jam.log" ||
		string(read.Files[0].Content) != "page 3" || read.Body != "It is fixed." || read.BodyHTML != "<p>It is <strong>fixed</strong>.</p>" {
		t.Errorf("the message taken carries %+v; want the answer as it was formatted and its file", read)
	}

	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var listed struct {
			Items []struct {
				ID      uint `json:"id"`
				Sending *struct {
					State string `json:"state"`
				} `json:"sending"`
			} `json:"items"`
		}

		admin.must(admin.api(http.MethodGet, articles, nil), http.StatusOK).Data(t, &listed)

		state := ""
		for _, item := range listed.Items {
			if item.ID == written.ID && item.Sending != nil {
				state = item.Sending.State
			}
		}

		if state == "sent" {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("after the server took it the answer reads %q, want sent", state)
		}
	}
}

// A queue's signature is kept with the queue over HTTP and handed to whoever
// writes an answer in one of its tickets with QubitDesk's placeholders filled for
// the ticket, the agent writing and the queue; one longer than a signature may
// be is refused by its field.
func TestAQueuesSignatureIsKeptAndFilledOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)
	path := "/queues/" + strconv.FormatUint(uint64(desk), 10)

	admin.must(admin.api(http.MethodPut, path, map[string]any{
		"signature": "Kind regards\n<QBD_CURRENT_UserFirstname>\n<QBD_QUEUE_Name> - <QBD_TICKET_Number>",
	}), http.StatusOK)

	var queue struct {
		Signature string `json:"signature"`
	}

	admin.must(admin.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &queue)

	if !strings.HasPrefix(queue.Signature, "Kind regards\n<QBD_CURRENT_UserFirstname>") {
		t.Errorf("the queue keeps the signature %q; want it as it was written", queue.Signature)
	}

	var ticket struct {
		ID     uint   `json:"id"`
		Number string `json:"number"`
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer jams", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	var signed struct {
		Signature string `json:"signature"`
	}

	admin.must(admin.api(http.MethodGet, "/tickets/"+strconv.FormatUint(uint64(ticket.ID), 10)+"/signature", nil),
		http.StatusOK).Data(t, &signed)

	if want := "Kind regards\nSystem\nService Desk - " + ticket.Number; signed.Signature != want {
		t.Errorf("an answer in the desk is signed %q, want %q", signed.Signature, want)
	}

	tooLong := admin.api(http.MethodPut, path, map[string]any{"signature": strings.Repeat("x", 2001)})

	var refused struct {
		Error struct {
			Param []string `json:"param"`
		} `json:"error"`
	}

	if err := json.Unmarshal([]byte(tooLong.Body), &refused); err != nil || tooLong.Status != http.StatusBadRequest ||
		!slices.Contains(refused.Error.Param, "signature") {
		t.Errorf("a signature of 2001 characters was answered %d %s, want its field refused", tooLong.Status, tooLong.Body)
	}
}

// A queue keeps the receipt a customer is answered with when their message by
// mail opens a ticket in it, and what the sender of an answer it takes no more
// is told, each as it was written; a receipt longer than one may be is refused
// by its field.
func TestAQueuesReceiptIsKeptOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	path := "/queues/" + strconv.FormatUint(uint64(theDesk(t, admin)), 10)

	admin.must(admin.api(http.MethodPut, path, map[string]any{
		"autoReply":         "Thank you - your message is ticket <QBD_TICKET_Number>.",
		"followUpRejection": "Ticket <QBD_TICKET_Number> is closed.",
	}), http.StatusOK)

	var queue struct {
		AutoReply         string `json:"autoReply"`
		FollowUpRejection string `json:"followUpRejection"`
	}

	admin.must(admin.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &queue)

	if queue.AutoReply != "Thank you - your message is ticket <QBD_TICKET_Number>." ||
		queue.FollowUpRejection != "Ticket <QBD_TICKET_Number> is closed." {
		t.Errorf("the queue keeps the receipt %q and the rejection %q; want them as they were written",
			queue.AutoReply, queue.FollowUpRejection)
	}

	tooLong := admin.api(http.MethodPut, path, map[string]any{"autoReply": strings.Repeat("x", 2001)})

	var refused struct {
		Error struct {
			Param []string `json:"param"`
		} `json:"error"`
	}

	if err := json.Unmarshal([]byte(tooLong.Body), &refused); err != nil || tooLong.Status != http.StatusBadRequest ||
		!slices.Contains(refused.Error.Param, "autoReply") {
		t.Errorf("a receipt of 2001 characters was answered %d %s, want its field refused", tooLong.Status, tooLong.Body)
	}
}

// A customer whose message opens a ticket is answered with the queue's receipt
// over mail, end to end: the mailbox is read, the ticket opened, and within the
// minute the local server takes the receipt for the customer alone, marked as
// no person's answer to their message, its placeholders filled and formatted as
// the queue's text is. An absence reply arriving beside it opens a ticket and is
// answered with nothing.
func TestAMessageOpeningATicketIsAnsweredWithAReceiptOverMail(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")
	port := imapForTheApplication(t,
		"From: Carl <carl@example.com>\r\nTo: desk@example.com\r\nSubject: Printer jams\r\n"+
			"Message-ID: <m1@example.com>\r\n\r\nIt jams on every page.\r\n",
		"From: Away <away@example.com>\r\nTo: desk@example.com\r\nSubject: Out of office\r\n"+
			"Message-ID: <m2@example.com>\r\nAuto-Submitted: auto-replied\r\n\r\nBack on Monday.\r\n")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}), http.StatusOK)

	systemAddress(t, admin, desk, "desk@example.com")
	admin.must(admin.api(http.MethodPut, "/queues/"+strconv.FormatUint(uint64(desk), 10), map[string]any{
		"autoReplyHtml": "<p>Thank you - your message is <b>ticket &lt;QBD_TICKET_Number&gt;</b>.</p>",
	}), http.StatusOK)

	var mailAccount struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts", map[string]any{
		"name": "Support", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": desk,
		"active": false,
	}), http.StatusCreated).Data(t, &mailAccount)

	var reading struct {
		Opened int `json:"opened"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts/"+strconv.FormatUint(uint64(mailAccount.ID), 10)+"/read", nil),
		http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 2 {
		t.Fatalf("the reading opened %d tickets, want one for each message", reading.Opened)
	}

	receipt := smtp.WaitFor(t, 1, 90*time.Second)[0]
	message := string(receipt.Data)

	if !slices.Equal(receipt.To, []string{"carl@example.com"}) || !strings.Contains(message, "Auto-Submitted: auto-replied") ||
		!strings.Contains(message, "In-Reply-To: <m1@example.com>") || !strings.Contains(message, "Re: Printer jams") ||
		!strings.Contains(message, "Thank you - your message is ticket ") || strings.Contains(message, "<QBD_") {
		t.Errorf("the receipt went to %v and reads:\n%s\nwant it to Carl alone, answering his message, filled", receipt.To, message)
	}

	if read := mailbox.Parse(receipt.Data); !strings.HasPrefix(read.BodyHTML, "<p>Thank you - your message is <strong>ticket 2") {
		t.Errorf("the receipt is formatted as %q; want it as the queue's text is", read.BodyHTML)
	}

	var away struct {
		Items []struct {
			ID uint `json:"id"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/tickets?text=Monday", nil), http.StatusOK).Data(t, &away)

	if len(away.Items) != 1 {
		t.Fatalf("the tickets saying the absence reply's words are %+v, want its one", away.Items)
	}

	var articles struct {
		Items []struct {
			Sending *struct{} `json:"sending"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(away.Items[0].ID, "articles"), nil), http.StatusOK).Data(t, &articles)

	for _, article := range articles.Items {
		if article.Sending != nil {
			t.Error("the absence reply was answered with a receipt")
		}
	}
}

// A notification set up to go out by mail reaches an agent's mailbox as well,
// end to end: a ticket opened, the agent who works its queue told, and within
// the minute the local server takes the notification for the agent's address,
// in their language, from the installation's own, marked as no person's.
func TestANotificationGoesOutByMail(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	desk := theDesk(t, admin)

	agnes.must(agnes.api(http.MethodPut, "/me/language", map[string]string{"language": "de"}), http.StatusOK)

	admin.must(admin.api(http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}), http.StatusOK)

	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Opened", "events": []string{"TicketCreate"}, "recipients": []string{"AgentWritePermissions"},
		"byMail": true,
		"messages": []map[string]string{
			{"language": "en", "subject": "New: <QBD_TICKET_Title>", "body": "A ticket was opened."},
			{"language": "de", "subject": "Neu: <QBD_TICKET_Title>", "bodyHtml": "<p>Ein <b>Ticket</b> wurde eröffnet.</p>"},
		},
	}), http.StatusCreated)

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer jams", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated)

	sent := smtp.WaitFor(t, 1, 90*time.Second)[0]

	read := mailbox.Parse(sent.Data)
	if !slices.Equal(sent.To, []string{"agnes@example.com"}) || sent.From != "desk@example.com" ||
		read.Subject != "Neu: Printer jams" || !strings.Contains(read.Body, "Ein Ticket wurde eröffnet.") ||
		read.BodyHTML != "<p><strong>Neu: Printer jams</strong></p><p>Ein <strong>Ticket</strong> wurde eröffnet.</p>" ||
		!read.Automatic {
		t.Errorf("the notification went from %q to %v as %+v; want Agnes's, in German, formatted, from the desk, no person's",
			sent.From, sent.To, read)
	}
}
