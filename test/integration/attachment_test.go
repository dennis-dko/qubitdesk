//go:build integration

package integration

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"testing"
)

type attachmentResponse struct {
	ID          uint   `json:"id"`
	ArticleID   uint   `json:"articleId"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
	ContentID   string `json:"contentId"`
}

// A file is attached to an article over HTTP, listed with it, and downloaded
// whole as plain bytes whatever it was sent as - and only through its own
// ticket; a request larger than one file is refused before it is read.
func TestAFileIsAttachedListedAndDownloadedOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	open := func(title string) uint {
		var ticket ticketResponse

		admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
			"title": title, "queueId": desk, "body": "It jams.",
		}), http.StatusCreated).Data(t, &ticket)

		return ticket.ID
	}

	printer := open("Printer")

	var articles struct {
		Items []struct {
			ID          uint                 `json:"id"`
			Attachments []attachmentResponse `json:"attachments"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(printer, "articles"), nil), http.StatusOK).Data(t, &articles)

	if len(articles.Items) == 0 || articles.Items[0].Attachments == nil {
		t.Fatalf("the articles read as %+v; want the first with an empty list of files", articles.Items)
	}

	first := articles.Items[0].ID
	content := []byte("<html><script>alert(1)</script></html>")

	var kept attachmentResponse

	admin.must(uploadTyped(admin, ticketPath(printer, "articles", strconv.FormatUint(uint64(first), 10), "attachments"),
		"page.html", "text/html", content), http.StatusCreated).Data(t, &kept)

	if kept.Filename != "page.html" || kept.ContentType != "text/html" || kept.Size != len(content) || kept.ArticleID != first {
		t.Errorf("the file was kept as %+v", kept)
	}

	admin.must(admin.api(http.MethodGet, ticketPath(printer, "articles"), nil), http.StatusOK).Data(t, &articles)

	if files := articles.Items[0].Attachments; len(files) != 1 || files[0].ID != kept.ID {
		t.Errorf("the first article lists %+v; want the file just attached", files)
	}

	download := admin.api(http.MethodGet, ticketPath(printer, "attachments", strconv.FormatUint(uint64(kept.ID), 10)), nil)
	if download.Status != http.StatusOK || !bytes.Equal(download.Body, content) {
		t.Fatalf("downloading the file was answered %d with %q", download.Status, download.Body)
	}

	if got := download.Header.Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("a page somebody uploaded was served as %q; it may only ever go back as bytes", got)
	}

	scanner := open("Scanner")
	elsewhere := admin.api(http.MethodGet, ticketPath(scanner, "attachments", strconv.FormatUint(uint64(kept.ID), 10)), nil)

	if elsewhere.Status != http.StatusNotFound {
		t.Errorf("the file read through another ticket was answered %d, want 404", elsewhere.Status)
	}

	tooLarge := admin.upload(ticketPath(printer, "articles", strconv.FormatUint(uint64(first), 10), "attachments"),
		"file", "big.bin", make([]byte, 21<<20), nil)
	if tooLarge.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("a request of 21 MB was answered %d, want 413", tooLarge.Status)
	}

	// Its files go with a ticket, before the articles they hang from.
	admin.must(admin.api(http.MethodDelete, ticketPath(printer), nil), http.StatusNoContent, http.StatusOK)
}

// A picture and a PDF are shown under their own type and name, told by their first
// bytes and by nothing the sender said of them: a page called a picture, and a
// picture that can carry a script, go back as bytes there as well. What is shown is
// reached as what is downloaded is.
func TestAFileIsShownUnderItsOwnTypeOnlyWhereItIsAPictureOrAPDF(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	files := []struct {
		name, sentAs string
		content      []byte
		want         string
	}{
		{"photo.png", "text/html", []byte("\x89PNG\r\n\x1a\n and what follows"), "image/png"},
		{"photo.jpg", "image/jpeg", []byte("\xff\xd8\xff\xe0 and what follows"), "image/jpeg"},
		{"drawn.gif", "image/gif", []byte("GIF89a and what follows"), "image/gif"},
		{"small.webp", "image/webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 and what follows"), "image/webp"},
		{"old.bmp", "image/bmp", []byte("BM and what follows"), "image/bmp"},
		{"what #1? 100 %.pdf", "", []byte("%PDF-1.7 and what follows"), "application/pdf"},
		{"page.png", "image/png", []byte("<html><script>alert(1)</script></html>"), "application/octet-stream"},
		{"plan.svg", "image/svg+xml", []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"), "application/octet-stream"},
		{"notes.txt", "text/plain", []byte("page 3"), "application/octet-stream"},
	}

	sent := make([]map[string]any, 0, len(files))
	for _, file := range files {
		sent = append(sent, map[string]any{"filename": file.name, "contentType": file.sentAs, "content": file.content})
	}

	var printer, scanner ticketResponse

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated).Data(t, &printer)
	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Scanner", "queueId": desk, "body": "It hums.",
	}), http.StatusCreated).Data(t, &scanner)

	var written struct {
		Attachments []attachmentResponse `json:"attachments"`
	}

	admin.must(admin.api(http.MethodPost, ticketPath(printer.ID, "articles"), map[string]any{
		"channel": "note", "body": "What was sent.", "attachments": sent,
	}), http.StatusCreated).Data(t, &written)

	shownAt := func(ticket uint, file attachmentResponse) string {
		return ticketPath(ticket, "attachments", strconv.FormatUint(uint64(file.ID), 10), url.PathEscape(file.Filename))
	}

	for i, file := range files {
		kept := written.Attachments[i]
		if kept.Filename != file.name {
			t.Fatalf("the file %q was kept as %+v", file.name, kept)
		}

		shown := admin.api(http.MethodGet, shownAt(printer.ID, kept), nil)

		if got := shown.Header.Get("Content-Type"); shown.Status != http.StatusOK || !bytes.Equal(shown.Body, file.content) || got != file.want {
			t.Errorf("%s was shown with %d as %q and %q; want its bytes as %q", file.name, shown.Status, got, shown.Body, file.want)
		}
	}

	if elsewhere := admin.api(http.MethodGet, shownAt(scanner.ID, written.Attachments[0]), nil); elsewhere.Status != http.StatusNotFound {
		t.Errorf("a picture shown through another ticket was answered %d, want 404", elsewhere.Status)
	}
}

// An article is written with its files in the request that writes it, their
// content in base64: the files are handed back with it, listed under it and
// downloaded whole, a file of two and a half megabytes passing where an
// ordinary body may hold two; and a request carrying more than an article's
// files may hold together is refused before it is read.
func TestAnArticleIsWrittenWithItsFilesOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var ticket ticketResponse

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	photo := bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, 5<<18)

	var written struct {
		ID          uint                 `json:"id"`
		Attachments []attachmentResponse `json:"attachments"`
	}

	admin.must(admin.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
		"channel": "note", "body": "The log and a photo.",
		"attachments": []map[string]any{
			{"filename": "jam.log", "contentType": "text/plain", "content": []byte("page 3")},
			{"filename": "photo.png", "contentType": "image/png", "content": photo},
		},
	}), http.StatusCreated).Data(t, &written)

	if len(written.Attachments) != 2 || written.Attachments[1].Filename != "photo.png" ||
		written.Attachments[1].Size != len(photo) || written.Attachments[0].ArticleID != written.ID {
		t.Fatalf("the article written hands back %+v; want its two files", written.Attachments)
	}

	var articles struct {
		Items []struct {
			ID          uint                 `json:"id"`
			Attachments []attachmentResponse `json:"attachments"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(ticket.ID, "articles"), nil), http.StatusOK).Data(t, &articles)

	if last := articles.Items[len(articles.Items)-1]; last.ID != written.ID || len(last.Attachments) != 2 {
		t.Errorf("the article lists %+v; want the two files it was written with", last)
	}

	download := admin.api(http.MethodGet,
		ticketPath(ticket.ID, "attachments", strconv.FormatUint(uint64(written.Attachments[1].ID), 10)), nil)
	if download.Status != http.StatusOK || !bytes.Equal(download.Body, photo) {
		t.Errorf("downloading the photo was answered %d with %d bytes, want the %d written",
			download.Status, len(download.Body), len(photo))
	}

	tooLarge := admin.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
		"channel": "note", "body": "Too much.",
		"attachments": []map[string]any{{"filename": "big.bin", "content": make([]byte, 26<<20)}},
	})
	if tooLarge.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("an article carrying 26 MB was answered %d, want 413", tooLarge.Status)
	}
}

// A ticket takes its files along in the request that opens it, in the portal as at the
// service desk, and a customer's answer does as well - past what an ordinary body may
// hold, up to what an article's files may.
func TestATicketAndACustomersAnswerTakeTheirFilesAlongOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{"name": "Carl", "email": "carl@example.com"}),
		http.StatusCreated, http.StatusOK).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")
	photo := bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0xE0}, 5<<18)

	written := func(more map[string]any) map[string]any {
		body := map[string]any{
			"body": "See the photo.", "attachments": []map[string]any{{"filename": "jam.jpg", "contentType": "image/jpeg", "content": photo}},
		}
		maps.Copy(body, more)

		return body
	}

	files := func(c *client, path string) []attachmentResponse {
		t.Helper()

		var articles struct {
			Items []struct {
				Attachments []attachmentResponse `json:"attachments"`
			} `json:"items"`
		}

		c.must(c.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &articles)

		if len(articles.Items) == 0 {
			t.Fatalf("%s lists no article", path)
		}

		return articles.Items[len(articles.Items)-1].Attachments
	}

	var opened, asked ticketResponse

	agent.must(agent.api(http.MethodPost, "/tickets", written(map[string]any{"title": "Printer", "queueId": desk})),
		http.StatusCreated).Data(t, &opened)

	if kept := files(agent, ticketPath(opened.ID, "articles")); len(kept) != 1 || kept[0].Filename != "jam.jpg" || kept[0].Size != len(photo) {
		t.Errorf("the ticket opened keeps %+v; want its photo", kept)
	}

	customer.must(customer.api(http.MethodPost, "/portal/tickets", written(map[string]any{"title": "Printer"})),
		http.StatusCreated).Data(t, &asked)

	theirs := path("/portal/tickets/", asked.ID, "/articles")

	if kept := files(customer, theirs); len(kept) != 1 || kept[0].Size != len(photo) {
		t.Errorf("the ticket Carl opened keeps %+v; want his photo", kept)
	}

	var answer struct {
		ID          uint                 `json:"id"`
		Attachments []attachmentResponse `json:"attachments"`
	}

	customer.must(customer.api(http.MethodPost, theirs, written(nil)), http.StatusCreated).Data(t, &answer)

	if kept := files(customer, theirs); len(answer.Attachments) != 1 || len(kept) != 1 || kept[0] != answer.Attachments[0] ||
		kept[0].ArticleID != answer.ID {
		t.Errorf("Carl's answer hands back %+v and keeps %+v; want his photo both times", answer.Attachments, kept)
	}

	if got := customer.api(http.MethodPost, theirs, map[string]any{
		"body": "Too much.", "attachments": []map[string]any{{"filename": "big.bin", "content": make([]byte, 26<<20)}},
	}); got.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("an answer carrying 26 MB was answered %d, want 413", got.Status)
	}
}

// A picture sent with an article, an agent's or a customer's, stands in its text for
// both of them: its file says what the text calls it, and is shown under its own type
// where every picture is. A file beside the text is called nothing.
func TestAPictureStandsInItsArticleOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{"name": "Carl", "email": "carl@example.com"}),
		http.StatusCreated, http.StatusOK).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")

	var ticket ticketResponse

	agent.must(agent.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "contactId": carl.ID, "customerVisible": true, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	const kept = `<p>See <img src="cid:jam@page" alt="the jam">.</p>`

	picture := []byte("\x89PNG\r\n\x1a\n and what follows")
	sent := map[string]any{
		"bodyHtml":        `<p onclick="x()">See <img src="cid:jam@page" alt="the jam" onload="x()">.</p>`,
		"customerVisible": true,
		"attachments": []map[string]any{
			{"filename": "jam.log", "content": []byte("page 3")},
			{"filename": "jam.png", "content": picture, "contentId": "jam@page"},
		},
	}

	type article struct {
		BodyHTML    string               `json:"bodyHtml"`
		Attachments []attachmentResponse `json:"attachments"`
	}

	readers := map[*client]string{agent: ticketPath(ticket.ID), customer: path("/portal/tickets/", ticket.ID)}

	stands := func(when string, reader *client, read article) {
		t.Helper()

		if len(read.Attachments) != 2 || read.BodyHTML != kept || read.Attachments[0].ContentID != "" ||
			read.Attachments[1].ContentID != "jam@page" {
			t.Fatalf("%s it reads %+v; want the picture in the text, called by its file, and the log beside it", when, read)
		}

		shown := reader.api(http.MethodGet, readers[reader]+"/attachments/"+
			strconv.FormatUint(uint64(read.Attachments[1].ID), 10)+"/jam.png", nil)

		if got := shown.Header.Get("Content-Type"); shown.Status != http.StatusOK || got != "image/png" || !bytes.Equal(shown.Body, picture) {
			t.Errorf("%s the picture is shown with %d as %q", when, shown.Status, got)
		}
	}

	for writer, root := range readers {
		var written article

		writer.must(writer.api(http.MethodPost, root+"/articles", sent), http.StatusCreated).Data(t, &written)
		stands("written at "+root, writer, written)

		for reader, theirs := range readers {
			var articles struct {
				Items []article `json:"items"`
			}

			reader.must(reader.api(http.MethodGet, theirs+"/articles", nil), http.StatusOK).Data(t, &articles)
			stands("written at "+root+" and read at "+theirs, reader, articles.Items[len(articles.Items)-1])
		}
	}
}

// uploadTyped uploads one file in the field "file" under the type it declares,
// which upload - through CreateFormFile - always sends as plain bytes, so a case
// asking what becomes of a declared type could not tell.
func uploadTyped(c *client, path, filename, contentType string, content []byte) response {
	c.t.Helper()

	var body bytes.Buffer

	form := multipart.NewWriter(&body)

	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	header.Set("Content-Type", contentType)

	part, err := form.CreatePart(header)
	if err != nil {
		c.t.Fatalf("cannot build the upload: %v", err)
	}

	if _, err := part.Write(content); err != nil {
		c.t.Fatalf("cannot write the upload: %v", err)
	}

	if err := form.Close(); err != nil {
		c.t.Fatalf("cannot close the upload: %v", err)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		c.app.BaseURL()+"/api/v1"+path, &body)
	if err != nil {
		c.t.Fatalf("cannot build the request: %v", err)
	}

	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Origin", c.app.BaseURL())
	req.Header.Set("X-CSRF-Token", c.csrfToken())

	return c.send(req, http.MethodPost, path)
}
