//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// A forward's message brings the picture its quote shows within the page that shows it,
// called what the page calls it, and the log beside it as a file - both of them the
// forwarded article's, read from where they are kept, because nobody sent them again.
func TestAForwardSendsThePictureItQuotes(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	admin.must(admin.api(http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}), http.StatusOK)

	var ticket ticketResponse

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer jams", "queueId": theDesk(t, admin), "body": "It jams on every page.",
	}), http.StatusCreated).Data(t, &ticket)

	var original, forward struct {
		ID       uint   `json:"id"`
		BodyHTML string `json:"bodyHtml"`
	}

	const picture = "\x89PNG\r\n\x1a\n and what follows"

	admin.must(admin.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
		"bodyHtml": `<p>See <img src="cid:jam@page" alt="the jam">.</p>`,
		"attachments": []map[string]any{
			{"filename": "jam.log", "content": []byte("page 3")},
			{"filename": "jam.png", "content": []byte(picture), "contentId": "jam@page"},
		},
	}), http.StatusCreated).Data(t, &original)

	const quoted = `<p>Can you have a look?</p><blockquote><p>See <img src="cid:jam@page" alt="the jam">.</p></blockquote>`

	admin.must(admin.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
		"channel": "email", "to": "vendor@example.com", "bodyHtml": quoted, "forwards": original.ID,
	}), http.StatusCreated).Data(t, &forward)

	if forward.BodyHTML != quoted {
		t.Errorf("the forward says %q, want %q", forward.BodyHTML, quoted)
	}

	sent := smtp.WaitFor(t, 1, 90*time.Second)[0].Data

	for what, once := range map[string]string{
		"the page and its picture together": "multipart/related;",
		"what the page calls the picture":   "Content-Id: <jam@page>",
	} {
		if strings.Count(string(sent), once) != 1 {
			t.Errorf("%s: the message holds %q %d times, want once:\n%s", what, once, strings.Count(string(sent), once), sent)
		}
	}

	brought := map[string]string{}
	for _, file := range mailbox.Parse(sent).Files {
		brought[file.Name] = string(file.Content)
	}

	if len(brought) != 2 || brought["jam.log"] != "page 3" || brought["jam.png"] != picture {
		t.Errorf("the message brings %q; want the log and the picture", brought)
	}
}
