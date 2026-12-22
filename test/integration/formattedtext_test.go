//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
)

// formatted is a text as somebody sends it, with what must not come back, and
// formattedKept and formattedWords what is kept of it.
const (
	formatted = `<p onclick="x()">Hello <b>&lt;QBD_TICKET_Title&gt;</b>,</p><script>alert(1)</script>` +
		`<ul><li>see <a href="https://example.com/">there</a></li></ul>`
	formattedKept = `<p>Hello <strong>&lt;QBD_TICKET_Title&gt;</strong>,</p>` +
		`<ul><li>see <a href="https://example.com/">there</a></li></ul>`
	formattedWords = "Hello <QBD_TICKET_Title>,\n\n- see there <https://example.com/>"
)

// A formatted text module goes into the database as the API writes it down and
// is offered for a ticket with the ticket's own title in it, in its words and
// in its markup, where a title that looks like markup stays a title. New words
// for it take the formatting away.
func TestAFormattedTextModuleIsHandedOutAsItIsKept(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var made, read, changed, ticket struct {
		ID       uint   `json:"id"`
		Body     string `json:"body"`
		BodyHTML string `json:"bodyHtml"`
	}

	admin.must(admin.api(http.MethodPost, "/response-templates", map[string]any{
		"name": "Greeting", "bodyHtml": formatted,
	}), http.StatusCreated).Data(t, &made)

	address := "/response-templates/" + strconv.FormatUint(uint64(made.ID), 10)
	admin.must(admin.api(http.MethodGet, address, nil), http.StatusOK).Data(t, &read)

	if read.Body != formattedWords || read.BodyHTML != formattedKept {
		t.Errorf("the template is kept as %q and %q\nwant                    %q and %q",
			read.Body, read.BodyHTML, formattedWords, formattedKept)
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "<i>Printer</i>", "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	offered := templatesOffered(t, admin, ticket.ID)["Greeting"]

	const words, shown = "Hello <i>Printer</i>,\n\n- see there <https://example.com/>",
		`<p>Hello <strong>&lt;i&gt;Printer&lt;/i&gt;</strong>,</p>` +
			`<ul><li>see <a href="https://example.com/">there</a></li></ul>`

	if offered.Body != words || offered.BodyHTML != shown {
		t.Errorf("the template is offered as %q and %q\nwant                      %q and %q",
			offered.Body, offered.BodyHTML, words, shown)
	}

	admin.must(admin.api(http.MethodPut, address, map[string]any{"body": "Hello."}), http.StatusOK).Data(t, &changed)

	if changed.Body != "Hello." || changed.BodyHTML != "" {
		t.Errorf("given new words, the template is kept as %q and %q", changed.Body, changed.BodyHTML)
	}
}
