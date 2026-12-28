package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// aServer is an outgoing server set up, from noreply@example.com.
func aServer(context.Context) (model.OutgoingMail, error) {
	return model.OutgoingMail{
		Host: "127.0.0.1", Port: 25, Security: model.MailSecurityNone, From: "noreply@example.com",
	}, nil
}

// heard writes a customer's message by mail into a ticket, as the intake would.
func (f ticketFixture) heard(t *testing.T, ticket *model.Ticket, subject, messageID string) {
	t.Helper()

	if _, err := f.repo.AddArticle(context.Background(), &model.Article{
		TicketID: ticket.ID, Sender: model.SenderCustomer, Channel: model.ChannelEmail, CustomerVisible: true,
		Subject: subject, Body: "It still jams.", From: "Carl <carl@example.com>", MessageID: messageID,
		CreatedAt: time.Now().UTC(),
	}, nil, nil, false, nil); err != nil {
		t.Fatalf("hear %q: %v", subject, err)
	}
}

// An answer by mail is readied to go out from the address of the ticket's
// queue, under the customer's subject with the ticket's number behind the
// hook, as an answer to the customer's last message, shown to them, and put
// into the outbox due at once - its blind copy in the outbox alone.
func TestAnAnswerByMailWaitsToGoOutFromTheQueuesAddress(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	f.sendFrom(t, f.desk, "desk@example.com", "Service Desk")

	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")
	f.heard(t, ticket, "Printer jams", "m1@example.com")
	f.heard(t, ticket, "Re: Printer jams", "m2@example.com")

	written, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("email"), Body: ptr("It is fixed."),
		To: ptr("Carl Car <carl@example.com>"), Cc: ptr("anna@example.com"), Bcc: ptr("boss@example.com"),
	})
	if err != nil {
		t.Fatalf("answer by mail: %v", err)
	}

	if written.From != "Service Desk <desk@example.com>" || written.To != "Carl Car <carl@example.com>" ||
		written.Cc != "anna@example.com" {
		t.Errorf("from %q to %q cc %q; want the queue's address and the addresses given",
			written.From, written.To, written.Cc)
	}

	if want := "Re: Printer jams [Ticket#" + ticket.Number + "]"; written.Subject != want {
		t.Errorf("subject %q, want %q", written.Subject, want)
	}

	if written.InReplyTo != "m2@example.com" || !strings.HasPrefix(written.MessageID, ticket.Number+".") ||
		!strings.HasSuffix(written.MessageID, "@example.com") {
		t.Errorf("id %q answering %q; want one of the ticket's own, answering the customer's last message",
			written.MessageID, written.InReplyTo)
	}

	if !written.CustomerVisible || written.Sending == nil || written.Sending.Bcc != "boss@example.com" ||
		written.Sending.State() != model.SendingWaiting {
		t.Errorf("visible %v, sending %+v; want it shown to the customer and waiting with its blind copy",
			written.CustomerVisible, written.Sending)
	}

	due, err := f.repo.Due(ctx, time.Now().UTC(), 10)
	if err != nil || len(due) != 1 || due[0].ID != written.ID {
		t.Errorf("due: %+v (%v); want the answer", due, err)
	}
}

// An answer by mail goes out from the server's own address where the queue has
// none, and is refused while no server is set up, or without an address to go
// to, rather than kept to wait for nothing.
func TestAnAnswerByMailNeedsAServerAndSomebodyToGoTo(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	answer := func(to string) command.AddArticleCommand {
		return command.AddArticleCommand{Channel: ptr("email"), Body: ptr("It is fixed."), To: ptr(to)}
	}

	if _, err := f.tickets.AddArticle(ctx, f.agent, ticket.ID, answer("carl@example.com")); errorCode(err) !=
		"mailServerMissing" {
		t.Errorf("with no server set up an answer by mail answered %v, want mailServerMissing", err)
	}

	tickets := f.tickets.WithOutgoing(aServer)

	for _, to := range []string{"", "not an address", "carl@"} {
		if _, err := tickets.AddArticle(ctx, f.agent, ticket.ID, answer(to)); err == nil {
			t.Errorf("an answer by mail to %q was taken", to)
		}
	}

	written, err := tickets.AddArticle(ctx, f.agent, ticket.ID, answer("carl@example.com"))
	if err != nil {
		t.Fatal(err)
	}

	if written.From != "noreply@example.com" || written.Subject != "Re: Printer jams [Ticket#"+ticket.Number+"]" {
		t.Errorf("from %q under %q; want the server's address and the ticket's title answered", written.From,
			written.Subject)
	}
}

// The outbox sends what is due once a minute: what the server takes is sent,
// what fails in a way trying again can mend waits a while longer, and what it
// refuses for good is given up with the reason. Without a server set up nothing
// is tried and nothing counts as an attempt.
func TestTheOutboxSendsTriesAgainAndGivesUp(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	written := map[string]uint{}

	for _, to := range []string{"taken@example.com", "busy@example.com", "refused@example.com"} {
		article, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
			Channel: ptr("email"), Body: ptr("It is fixed."), To: ptr(to), Bcc: ptr("boss@example.com"),
		})
		if err != nil {
			t.Fatal(err)
		}

		written[to] = article.ID
	}

	busy := errors.New("421 try again later")
	handed := map[string][]string{}

	send := func(_ context.Context, _ model.OutgoingMail, _, from string, to []string, message []byte) error {
		handed[to[0]] = append([]string{from}, to...)

		switch {
		case !strings.Contains(string(message), "It is fixed."):
			return errors.New("no text")
		case to[0] == "busy@example.com":
			return busy
		case to[0] == "refused@example.com":
			return errors.New("550 no such recipient")
		}

		return nil
	}

	now := time.Now().UTC().Add(time.Second)
	outbox := service.NewMailOutboxService(f.repo, aServer, mailbox.Compose, mailbox.Recipients, send,
		func(err error) bool { return errors.Is(err, busy) }).WithClock(func() time.Time { return now })

	report, err := outbox.SendDue(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if report != (service.MailSendingReport{Sent: 1, Retried: 1, Failed: 1}) {
		t.Errorf("a minute's sending did %+v, want one each sent, tried again and given up", report)
	}

	if got := handed["taken@example.com"]; len(got) != 3 || got[0] != "noreply@example.com" || got[2] != "boss@example.com" {
		t.Errorf("handed to the server as %v; want from the server's address, to the address and the blind copy", got)
	}

	states := func() map[uint]*model.ArticleSending {
		articles, err := f.repo.Articles(ctx, ticket.ID)
		if err != nil {
			t.Fatal(err)
		}

		sendings := map[uint]*model.ArticleSending{}
		for _, article := range articles {
			sendings[article.ID] = article.Sending
		}

		return sendings
	}

	sendings := states()
	if sending := sendings[written["busy@example.com"]]; sending.State() != model.SendingWaiting ||
		!sending.NextAttemptAt.Equal(now.Add(time.Minute)) || sending.LastError != busy.Error() {
		t.Errorf("the busy one reads %+v; want it waiting a minute with the reason", sending)
	}

	if sending := sendings[written["refused@example.com"]]; sending.State() != model.SendingFailed ||
		sending.LastError != "550 no such recipient" {
		t.Errorf("the refused one reads %+v; want it given up with the server's reason", sending)
	}

	if sending := sendings[written["taken@example.com"]]; sending.State() != model.SendingSent {
		t.Errorf("the taken one reads %+v; want it sent", sending)
	}

	none := func(context.Context) (model.OutgoingMail, error) { return model.OutgoingMail{}, nil }
	now = now.Add(time.Minute)

	report, err = service.NewMailOutboxService(f.repo, none, mailbox.Compose, mailbox.Recipients, send,
		func(error) bool { return true }).WithClock(func() time.Time { return now }).SendDue(ctx)
	if err != nil || report != (service.MailSendingReport{}) {
		t.Errorf("with no server set up the sending did %+v (%v), want nothing", report, err)
	}

	if sending := states()[written["busy@example.com"]]; sending.Attempts != 1 {
		t.Errorf("with no server set up the busy one was tried: %+v", sending)
	}
}

// Why an answer was not sent is kept as the mail server said it, behind the address it
// was said about: the sentence around that is English, and an agent reads the reason on
// a German screen as well.
func TestWhyAnAnswerWasNotSentIsKeptInTheServersWords(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	smtp := smtptest.Start(t, "", "")
	smtp.Refuse("carl@example.com")

	server := func(context.Context) (model.OutgoingMail, error) {
		return model.OutgoingMail{
			Host: "127.0.0.1", Port: smtp.Port, Security: model.MailSecurityNone, From: "noreply@example.com",
		}, nil
	}

	answer, err := f.tickets.WithOutgoing(server).AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("email"), Body: ptr("It is fixed."), To: ptr("ada@example.com, Carl Customer <carl@example.com>"),
	})
	if err != nil {
		t.Fatal(err)
	}

	report, err := service.NewMailOutboxService(f.repo, server, mailbox.Compose, mailbox.Recipients, mailbox.Send,
		mailbox.Temporary).WithClock(func() time.Time { return time.Now().Add(time.Second) }).SendDue(ctx)
	if err != nil || report.Failed != 1 {
		t.Fatalf("the sending did %+v (%v), want one given up", report, err)
	}

	articles, err := f.repo.Articles(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, article := range articles {
		if article.ID == answer.ID && article.Sending.LastError != "carl@example.com: 550 5.1.1 No such user here. 5.1.1 Check the address." {
			t.Errorf("it was not sent because %q; want the address turned away and the server's words", article.Sending.LastError)
		}
	}
}

// The address an answer by mail is offered to, where the customer has not
// written by mail, is that of the contact the ticket is for, as a header reads
// to somebody - and nobody's where the ticket is for nobody, or for somebody
// without an address.
func TestAnAnswerByMailIsOfferedToTheContactsAddress(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	carl, _ := f.contacts.Save(ctx, &model.Contact{Name: "Carl Customer", Email: "carl@example.com", Valid: true})
	anna, _ := f.contacts.Save(ctx, &model.Contact{Name: "Anna", Valid: true})

	for _, c := range []struct {
		whom    string
		contact *uint
		want    string
	}{
		{"Carl", &carl.ID, "Carl Customer <carl@example.com>"},
		{"Anna, who has no address", &anna.ID, ""},
		{"nobody", nil, ""},
	} {
		ticket, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
			Title: ptr("Printer"), QueueID: &f.desk.ID, Body: ptr("It jams."), ContactID: c.contact,
		})
		if err != nil {
			t.Fatalf("open a ticket for %s: %v", c.whom, err)
		}

		if got, err := f.tickets.ContactAddress(ctx, ticket); err != nil || got != c.want {
			t.Errorf("a ticket for %s offers an answer by mail to %q (%v), want %q", c.whom, got, err, c.want)
		}
	}
}

// An answer by mail goes out with the files it was written with, so none is
// added to it afterwards: kept beside a message that went without it - or with
// it, had the minute's sending not come round yet - the file would say
// something about the message that nobody could check. A note still takes one.
func TestNoFileIsAddedToAnAnswerByMailOnceItIsWritten(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")
	file := command.AttachedFile{Name: "jam.txt", Type: "text/plain", Content: []byte("page 3")}

	answer, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("email"), Body: ptr("It is fixed."), To: ptr("carl@example.com"),
	})
	if err != nil {
		t.Fatalf("answer by mail: %v", err)
	}

	if _, err := tickets.AddAttachment(ctx, f.agent, ticket.ID, answer.ID, file); errorCode(err) != "mailAnswerFixed" {
		t.Errorf("a file added to an answer by mail answered %v, want mailAnswerFixed", err)
	}

	note, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("note"), Body: ptr("Checked the roller."),
	})
	if err != nil {
		t.Fatalf("write a note: %v", err)
	}

	if _, err := tickets.AddAttachment(ctx, f.agent, ticket.ID, note.ID, file); err != nil {
		t.Errorf("a file added to a note answered %v", err)
	}
}

// An article is written with its files in one go - each kept with it and named
// in the history - and refused whole where one of them is refused, so that
// nothing of it is left standing to be written a second time. An answer by
// mail takes its files along this way, as it takes none afterwards.
func TestAnArticleIsWrittenWithItsFilesOrNotAtAll(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	file := func(name string, size int) command.AttachedFile {
		return command.AttachedFile{Name: name, Type: "text/plain", Content: []byte(strings.Repeat("x", size))}
	}

	answer := func(files ...command.AttachedFile) command.AddArticleCommand {
		return command.AddArticleCommand{
			Channel: ptr("email"), Body: ptr("The log is attached."), To: ptr("carl@example.com"), Files: files,
		}
	}

	written, err := tickets.AddArticle(ctx, f.agent, ticket.ID, answer(file("jam.log", 6), file("photo.png", 4)))
	if err != nil {
		t.Fatalf("answer with two files: %v", err)
	}

	kept, err := tickets.Attachments(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(kept) != 2 || kept[0].ArticleID != written.ID || kept[0].Filename != "jam.log" ||
		kept[1].Filename != "photo.png" || kept[1].Size != 4 {
		t.Errorf("the answer keeps %+v; want its two files with it", kept)
	}

	history, err := tickets.History(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	attached := 0

	for _, entry := range history {
		if entry.Event == model.HistoryAttachment {
			attached++
		}
	}

	if attached != 2 {
		t.Errorf("the history names %d files attached, want 2", attached)
	}

	many := make([]command.AttachedFile, model.MaxMailFiles+1)
	for i := range many {
		many[i] = file("part.txt", 1)
	}

	for _, refused := range []struct {
		what  string
		files []command.AttachedFile
		code  string
	}{
		{"an empty file", []command.AttachedFile{file("fine.txt", 3), file("empty.txt", 0)}, "noFileUploaded"},
		{"a file too large", []command.AttachedFile{file("huge.bin", model.MaxAttachmentBytes+1)}, "attachmentTooLarge"},
		{"too many files", many, "tooManyFiles"},
		{"files too large together", []command.AttachedFile{
			file("a.bin", model.MaxArticleFilesBytes/2+1), file("b.bin", model.MaxArticleFilesBytes/2+1),
		}, "filesTooLarge"},
	} {
		if _, err := tickets.AddArticle(ctx, f.agent, ticket.ID, answer(refused.files...)); errorCode(err) != refused.code {
			t.Errorf("an answer with %s answered %v, want %s", refused.what, err, refused.code)
		}
	}

	articles, err := tickets.Articles(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(articles) != 2 {
		t.Errorf("after the refusals the ticket holds %d articles, want the opening and the answer", len(articles))
	}
}

// An answer by mail goes out with the files it was written with, each read
// back from the message by its name, its type and what it holds - which is what
// the customer's mail shows - beside the text.
func TestAnAnswerByMailGoesOutWithItsFiles(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	if _, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("email"), Body: ptr("The log is attached."), To: ptr("carl@example.com"),
		Files: []command.AttachedFile{
			{Name: "jam.log", Type: "text/plain", Content: []byte("page 3 jams")},
			{Name: "Störung.png", Type: "image/png", Content: []byte{0x89, 'P', 'N', 'G', 0, 1, 2}},
		},
	}); err != nil {
		t.Fatalf("answer with files: %v", err)
	}

	var sent []byte

	send := func(_ context.Context, _ model.OutgoingMail, _, _ string, _ []string, message []byte) error {
		sent = message

		return nil
	}

	now := time.Now().UTC().Add(time.Second)
	outbox := service.NewMailOutboxService(f.repo, aServer, mailbox.Compose, mailbox.Recipients, send,
		func(error) bool { return false }).WithClock(func() time.Time { return now })

	if report, err := outbox.SendDue(ctx); err != nil || report.Sent != 1 {
		t.Fatalf("a minute's sending did %+v (%v), want the answer sent", report, err)
	}

	read := mailbox.Parse(sent)
	if read.Body != "The log is attached." || len(read.Files) != 2 {
		t.Fatalf("the message sent reads %q with %d files; want the text and both files", read.Body, len(read.Files))
	}

	for i, want := range []struct{ name, kind, content string }{
		{"jam.log", "text/plain", "page 3 jams"},
		{"Störung.png", "image/png", "\x89PNG\x00\x01\x02"},
	} {
		if got := read.Files[i]; got.Name != want.name || got.ContentType != want.kind || string(got.Content) != want.content {
			t.Errorf("file %d of the message reads %q %q %q; want %q %q %q",
				i, got.Name, got.ContentType, got.Content, want.name, want.kind, want.content)
		}
	}
}

// An article is forwarded by mail to whom the agent names, under "Fwd:" and the
// article's subject with the ticket's number behind the hook, so that an answer
// finds the ticket; with the article's files, which go along without being sent
// again; as an answer to nothing, because it starts a conversation of its own;
// and shown to the customer only where the agent says so, because a forward is
// mostly to somebody else. Only by mail, and only an article of the ticket's
// own.
func TestAnArticleIsForwardedByMailWithItsFiles(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")
	f.heard(t, ticket, "Printer jams", "m1@example.com")

	original, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("note"), Subject: ptr("Photo of the jam"), Body: ptr("See the photo."),
		Files: []command.AttachedFile{{Name: "jam.png", Type: "image/png", Content: []byte("\x89PNG jam")}},
	})
	if err != nil {
		t.Fatalf("write the note with its photo: %v", err)
	}

	forward := func(channel string, article uint) command.AddArticleCommand {
		return command.AddArticleCommand{
			Channel: ptr(channel), Body: ptr("Can you have a look?"), To: ptr("vendor@example.com"),
			Forwards: &article,
		}
	}

	forwarded, err := tickets.AddArticle(ctx, f.agent, ticket.ID, forward("email", original.ID))
	if err != nil {
		t.Fatalf("forward the note: %v", err)
	}

	if forwarded.Subject != "Fwd: Photo of the jam [Ticket#"+ticket.Number+"]" || forwarded.InReplyTo != "" ||
		forwarded.CustomerVisible || forwarded.To != "vendor@example.com" {
		t.Errorf("the forward reads subject %q, answering %q, for the customer %v, to %q; want Fwd: and the "+
			"hook, answering nothing, kept from the customer, to the vendor",
			forwarded.Subject, forwarded.InReplyTo, forwarded.CustomerVisible, forwarded.To)
	}

	kept, err := tickets.Attachments(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	var copied []string

	for _, file := range kept {
		if file.ArticleID == forwarded.ID {
			copied = append(copied, file.Filename)
		}
	}

	if len(copied) != 1 || copied[0] != "jam.png" {
		t.Errorf("the forward goes with the files %v, want the note's photo", copied)
	}

	if _, err := tickets.AddArticle(ctx, f.agent, ticket.ID, forward("note", original.ID)); err == nil {
		t.Error("a note forwarded an article; only mail forwards")
	}

	other := f.open(t, f.agent, f.desk, "Screen flickers")

	if _, err := tickets.AddArticle(ctx, f.agent, other.ID, forward("email", original.ID)); apperror.KindOf(err) !=
		apperror.KindNotFound {
		t.Errorf("forwarding another ticket's article answered %v, want it not found", err)
	}
}

// A notification by mail goes out from the outbox each minute beside the
// answers, from the installation's address: what the server takes is sent,
// what fails in a way trying again can mend waits, and what it refuses for good
// is given up.
func TestANotificationByMailIsSentFromTheOutbox(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	told := memory.NewNotificationRepository()
	now := time.Now().UTC()
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	if err := told.Add(ctx, []model.Notification{
		{UserID: f.agentUser.ID, TicketID: ticket.ID, DefinitionID: 1, Subject: "New: Printer jams", Body: "Opened.",
			CreatedAt: now, MailTo: "taken@example.com"},
		{UserID: f.agentUser.ID, TicketID: ticket.ID, DefinitionID: 1, Subject: "Busy", Body: "Opened.",
			CreatedAt: now, MailTo: "busy@example.com"},
		{UserID: f.agentUser.ID, TicketID: ticket.ID, DefinitionID: 1, Subject: "Refused", Body: "Opened.",
			CreatedAt: now, MailTo: "refused@example.com"},
	}); err != nil {
		t.Fatal(err)
	}

	busy := errors.New("421 try again later")
	handed := map[string]string{}

	send := func(_ context.Context, _ model.OutgoingMail, _, from string, to []string, message []byte) error {
		handed[to[0]] = from

		switch {
		case !strings.Contains(string(message), "Opened."):
			return errors.New("no text")
		case to[0] == "busy@example.com":
			return busy
		case to[0] == "refused@example.com":
			return errors.New("550 no such recipient")
		}

		return nil
	}

	outbox := service.NewMailOutboxService(f.repo, aServer, mailbox.Compose, mailbox.Recipients, send,
		func(err error) bool { return errors.Is(err, busy) }).
		WithNotifications(told, mailbox.ComposeNotification).WithClock(func() time.Time { return now.Add(time.Second) })

	report, err := outbox.SendDue(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if report != (service.MailSendingReport{Sent: 1, Retried: 1, Failed: 1}) {
		t.Errorf("a minute's sending did %+v, want one each sent, tried again and given up", report)
	}

	if handed["taken@example.com"] != "noreply@example.com" {
		t.Errorf("the notification was handed over from %q; want the server's address", handed["taken@example.com"])
	}

	later, _ := told.Due(ctx, now.Add(time.Hour), 10)
	if len(later) != 1 || later[0].To != "busy@example.com" || later[0].Attempts != 1 {
		t.Errorf("due later: %+v; want the busy one alone, tried once", later)
	}
}
