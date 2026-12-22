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

// formattedArticle is an article or a notification as the API hands it out, its
// text only.
type formattedArticle struct {
	ID       uint   `json:"id"`
	TicketID uint   `json:"ticketId"`
	Body     string `json:"body"`
	BodyHTML string `json:"bodyHtml"`
}

// formattedArticles are the articles of a ticket, read under tickets or the
// portal's.
func formattedArticles(t *testing.T, reader *client, tickets string, ticket uint) []formattedArticle {
	t.Helper()

	var listed struct {
		Items []formattedArticle `json:"items"`
	}

	reader.must(reader.api(http.MethodGet, path(tickets+"/", ticket, "/articles"), nil), http.StatusOK).Data(t, &listed)

	return listed.Items
}

// What an agent and a customer write in a ticket is kept as they formatted it,
// on every database, and each reads what the other wrote so: the article a
// ticket opens with, and the answers to it.
func TestAnArticleIsReadAsItWasFormatted(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var carl, opened, ordered struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl", "email": "carl@example.com",
	}), http.StatusCreated).Data(t, &carl)

	customer := portalCustomer(t, a, admin, carl.ID, "carl@example.com")

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "contactId": carl.ID, "customerVisible": true, "bodyHtml": formatted,
	}), http.StatusCreated).Data(t, &opened)
	customer.must(customer.api(http.MethodPost, "/portal/tickets", map[string]any{
		"title": "Printer", "bodyHtml": formatted,
	}), http.StatusCreated).Data(t, &ordered)

	for _, ticket := range []uint{opened.ID, ordered.ID} {
		for _, answer := range []struct {
			as     *client
			path   string
			fields map[string]any
		}{
			{admin, "/tickets/", map[string]any{"customerVisible": true, "bodyHtml": formatted}},
			{customer, "/portal/tickets/", map[string]any{"bodyHtml": formatted}},
		} {
			var written formattedArticle

			answer.as.must(answer.as.api(http.MethodPost, path(answer.path, ticket, "/articles"), answer.fields),
				http.StatusCreated).Data(t, &written)

			if written.Body != formattedWords || written.BodyHTML != formattedKept {
				t.Errorf("written under %s, the answer reads %+v", answer.path, written)
			}
		}

		for tickets, reader := range map[string]*client{"/tickets": admin, "/portal/tickets": customer} {
			read := formattedArticles(t, reader, tickets, ticket)
			if len(read) != 3 {
				t.Fatalf("under %s ticket %d holds %+v; want what it opened with and two answers", tickets, ticket, read)
			}

			for _, article := range read {
				if article.Body != formattedWords || article.BodyHTML != formattedKept {
					t.Errorf("read under %s, article %d is %q and %q\nwant %q and %q", tickets, article.ID,
						article.Body, article.BodyHTML, formattedWords, formattedKept)
				}
			}
		}
	}

	// A text without any formatting to it needs no more than its words.
	admin.must(admin.api(http.MethodPost, path("/tickets/", opened.ID, "/articles"), map[string]any{
		"bodyHtml": "<p>It works.</p>",
	}), http.StatusCreated)

	if read := formattedArticles(t, admin, "/tickets", opened.ID); read[len(read)-1].Body != "It works." ||
		read[len(read)-1].BodyHTML != "" {
		t.Errorf("words sent as markup are read as %+v", read[len(read)-1])
	}
}

// Every text of a queue goes into the database as the API writes it down, on
// every database, and one changed to new words is those words alone. An answer
// is signed with the signature's formatting and the ticket's own title in it,
// where a title that looks like markup stays a title.
func TestTheTextsOfAQueueAreKeptAsTheyWereFormatted(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	fields := []string{"signature", "autoReply", "followUpRejection"}

	var made, queue map[string]any

	sent := map[string]any{"name": "Second level"}
	for i, field := range fields {
		sent[field+"Html"] = formatted + "<p>" + strconv.Itoa(i) + "</p>"
	}

	admin.must(admin.api(http.MethodPost, "/queues", sent), http.StatusCreated).Data(t, &made)

	id := uint(made["id"].(float64))
	admin.must(admin.api(http.MethodGet, path("/queues/", id), nil), http.StatusOK).Data(t, &queue)

	for i, field := range fields {
		words, markup := formattedWords+"\n\n"+strconv.Itoa(i), formattedKept+"<p>"+strconv.Itoa(i)+"</p>"
		if queue[field] != words || queue[field+"Html"] != markup {
			t.Errorf("the queue keeps its %s as %q and %q\nwant %q and %q", field, queue[field], queue[field+"Html"], words, markup)
		}
	}

	var ticket struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "<i>Printer</i>", "queueId": id, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	var signed struct {
		Signature     string `json:"signature"`
		SignatureHTML string `json:"signatureHtml"`
	}

	admin.must(admin.api(http.MethodGet, path("/tickets/", ticket.ID, "/signature"), nil), http.StatusOK).Data(t, &signed)

	const words, markup = "Hello <i>Printer</i>,\n\n- see there <https://example.com/>\n\n0",
		`<p>Hello <strong>&lt;i&gt;Printer&lt;/i&gt;</strong>,</p>` +
			`<ul><li>see <a href="https://example.com/">there</a></li></ul><p>0</p>`

	if signed.Signature != words || signed.SignatureHTML != markup {
		t.Errorf("an answer is signed %q and %q\nwant %q and %q", signed.Signature, signed.SignatureHTML, words, markup)
	}

	for _, field := range fields {
		admin.must(admin.api(http.MethodPut, path("/queues/", id), map[string]any{field: "Bye."}), http.StatusOK)
	}

	admin.must(admin.api(http.MethodGet, path("/queues/", id), nil), http.StatusOK).Data(t, &queue)

	for _, field := range fields {
		if queue[field] != "Bye." || queue[field+"Html"] != "" {
			t.Errorf("given new words, the queue keeps its %s as %q and %q", field, queue[field], queue[field+"Html"])
		}
	}
}

// An article of the knowledge base is read as it was formatted, on every
// database: by the staff, and by somebody signed in to nothing where it is
// public. A search reads its words and not the markup beside them, and new words
// take the formatting away.
func TestAnArticleOfTheKnowledgeBaseIsReadAsItWasFormatted(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var printers, made, changed formattedArticle

	admin.must(admin.api(http.MethodPost, "/faq/categories", map[string]any{"name": "Printers"}),
		http.StatusCreated).Data(t, &printers)
	admin.must(admin.api(http.MethodPost, "/faq/articles", map[string]any{
		"categoryId": printers.ID, "title": "Toner", "visibility": "public", "bodyHtml": formatted,
	}), http.StatusCreated).Data(t, &made)

	for articles, reader := range map[string]*client{"/faq/articles": admin, "/portal/faq/articles": a.newClient()} {
		var listed struct {
			Items []formattedArticle `json:"items"`
		}

		var one formattedArticle

		reader.must(reader.api(http.MethodGet, articles+"?q=see+there", nil), http.StatusOK).Data(t, &listed)
		reader.must(reader.api(http.MethodGet, path(articles+"/", made.ID), nil), http.StatusOK).Data(t, &one)

		for _, read := range append(listed.Items, one) {
			if read.Body != formattedWords || read.BodyHTML != formattedKept {
				t.Errorf("%s reads %q and %q\nwant %q and %q", articles, read.Body, read.BodyHTML, formattedWords, formattedKept)
			}
		}

		if len(listed.Items) != 1 {
			t.Errorf("searching %s for what the article says found %d", articles, len(listed.Items))
		}

		reader.must(reader.api(http.MethodGet, articles+"?q=strong", nil), http.StatusOK).Data(t, &listed)

		if len(listed.Items) != 0 {
			t.Errorf("searching %s for the name of a tag found %+v", articles, listed.Items)
		}
	}

	admin.must(admin.api(http.MethodPut, path("/faq/articles/", made.ID), map[string]any{"body": "Hello."}),
		http.StatusOK).Data(t, &changed)

	if changed.Body != "Hello." || changed.BodyHTML != "" {
		t.Errorf("given new words, the article is kept as %q and %q", changed.Body, changed.BodyHTML)
	}
}

// What a notification says goes into the database as the API writes it down, on
// every database, and whoever is told reads it formatted with the ticket's own
// title in it, in the list and on its own.
func TestANotificationIsToldAsItWasFormatted(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")

	var made, read struct {
		ID       uint               `json:"id"`
		Messages []formattedArticle `json:"messages"`
	}

	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Opened", "events": []string{"TicketCreate"}, "recipients": []string{"AgentWritePermissions"},
		"messages": []map[string]string{{"language": "en", "subject": "New", "bodyHtml": formatted}},
	}), http.StatusCreated).Data(t, &made)
	admin.must(admin.api(http.MethodGet, path("/notification-definitions/", made.ID), nil), http.StatusOK).Data(t, &read)

	if len(read.Messages) != 1 || read.Messages[0].Body != formattedWords || read.Messages[0].BodyHTML != formattedKept {
		t.Errorf("the notification says %+v\nwant %q and %q", read.Messages, formattedWords, formattedKept)
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "<i>Printer</i>", "queueId": theDesk(t, admin), "body": "It jams.",
	}), http.StatusCreated)

	var told struct {
		Items []formattedArticle `json:"items"`
	}

	agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

	if len(told.Items) != 1 {
		t.Fatalf("Agnes was told %+v, want one notification", told.Items)
	}

	var one formattedArticle

	agnes.must(agnes.api(http.MethodGet, path("/me/notifications/", told.Items[0].ID), nil), http.StatusOK).Data(t, &one)

	const words, markup = "Hello <i>Printer</i>,\n\n- see there <https://example.com/>",
		`<p>Hello <strong>&lt;i&gt;Printer&lt;/i&gt;</strong>,</p>` +
			`<ul><li>see <a href="https://example.com/">there</a></li></ul>`

	for name, got := range map[string]formattedArticle{"in the list": told.Items[0], "on its own": one} {
		if got.Body != words || got.BodyHTML != markup {
			t.Errorf("%s, Agnes reads %q and %q\nwant %q and %q", name, got.Body, got.BodyHTML, words, markup)
		}
	}
}

// What a macro's step writes is kept as the API formats it, and the ticket its job
// takes gets an article formatted the same.
func TestAJobWritesWhatItsMacroSaysAsItWasFormatted(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)
	printer := openTicket(t, admin, desk, "Printer", nil)

	var made, read macroResponse

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Greet", "actions": []map[string]any{
		{"type": "ArticleCreate", "parameters": map[string]string{"channel": "note", "bodyHtml": formatted}},
	}}), http.StatusCreated).Data(t, &made)
	admin.must(admin.api(http.MethodGet, path("/macros/", made.ID, ""), nil), http.StatusOK).Data(t, &read)

	if kept := read.Actions[0].Parameters; kept["body"] != formattedWords || kept["bodyHtml"] != formattedKept {
		t.Errorf("the step is kept as %q and %q\nwant                %q and %q",
			kept["body"], kept["bodyHtml"], formattedWords, formattedKept)
	}

	var job struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
		"name": "Greet the desk", "filter": queueFilter(desk), "macroIds": []uint{made.ID},
	}), http.StatusCreated).Data(t, &job)
	admin.must(admin.api(http.MethodPost, path("/jobs/", job.ID, "/run"), nil), http.StatusOK, http.StatusCreated)

	articles := formattedArticles(t, admin, "/tickets", printer.ID)

	if last := articles[len(articles)-1]; last.Body != formattedWords || last.BodyHTML != formattedKept {
		t.Errorf("the job wrote %q and %q\nwant      %q and %q", last.Body, last.BodyHTML, formattedWords, formattedKept)
	}
}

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
