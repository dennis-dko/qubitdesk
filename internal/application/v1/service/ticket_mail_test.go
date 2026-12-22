package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// mailFrom is a message from an address, with an id and the subject given.
func mailFrom(address, id, subject string) *model.InboundMail {
	return &model.InboundMail{
		From:      model.MailAddress{Name: "Carl Customer", Address: address},
		To:        []model.MailAddress{{Address: "desk@example.com"}},
		Subject:   subject,
		MessageID: id,
		Body:      "It jams on every page.",
	}
}

// onlyTicket is the one ticket in the desk, failing the case where there is not
// exactly one.
func onlyTicket(t *testing.T, f ticketFixture) *model.Ticket {
	t.Helper()

	listed, total, err := f.repo.List(context.Background(), repository.TicketFilter{QueueIDs: []uint{f.desk.ID}, Limit: 10})
	if err != nil || total != 1 {
		t.Fatalf("the desk holds %d tickets (%v), want one", total, err)
	}

	return listed[0]
}

// A message from a contact's address opens a ticket in the mailbox's queue for
// that contact and their organisation: the customer's article, shown to them,
// keeping what the header said and the file it carried.
func TestAMessageOpensATicketForTheContactItCameFrom(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	acme, _ := f.organisations.Save(ctx, &model.Organisation{Name: "Acme", Valid: true})
	carl, _ := f.contacts.Save(ctx, &model.Contact{Name: "Carl", Email: "carl@example.com", Valid: true,
		OrganisationID: &acme.ID})

	mail := mailFrom("CARL@example.com", "m1@example.com", "Printer jams")
	mail.Files = []model.InboundFile{{Name: "photo.jpg", ContentType: "image/jpeg", Content: []byte("jpeg")}}

	outcome, err := f.tickets.Receive(ctx, mail, f.desk.ID, nil)
	if err != nil || outcome != service.MailOpened {
		t.Fatalf("the message answered %q, %v; want a ticket opened", outcome, err)
	}

	ticket := onlyTicket(t, f)
	if ticket.Title != "Printer jams" || ticket.Channel != model.ChannelEmail || ticket.ContactID == nil ||
		*ticket.ContactID != carl.ID || ticket.OrganisationID == nil || *ticket.OrganisationID != acme.ID {
		t.Errorf("the ticket was opened as %+v; want the subject, by mail, for Carl of Acme", ticket)
	}

	articles, _ := f.repo.Articles(ctx, ticket.ID)
	if len(articles) != 1 || articles[0].Sender != model.SenderCustomer || !articles[0].CustomerVisible ||
		articles[0].MessageID != "m1@example.com" || articles[0].From != "Carl Customer <CARL@example.com>" ||
		articles[0].ContactID == nil || *articles[0].ContactID != carl.ID {
		t.Errorf("the ticket holds %+v; want the customer's message as it arrived", articles)
	}

	files, _ := f.repo.Attachments(ctx, ticket.ID)
	if len(files) != 1 || files[0].Filename != "photo.jpg" || files[0].ArticleID != articles[0].ID {
		t.Errorf("the ticket keeps the files %+v; want the photo with its article", files)
	}

	if outcome, err := f.tickets.Receive(ctx, mailFrom("stranger@example.com", "m2@example.com", "Hello"),
		f.desk.ID, nil); err != nil || outcome != service.MailOpened {
		t.Errorf("a message from nobody known answered %q, %v; want a ticket opened all the same", outcome, err)
	}
}

// fragile is a ticket repository whose connection goes as soon as a file is
// written by itself.
type fragile struct{ repository.TicketRepository }

func (fragile) AddAttachment(
	context.Context, *model.Attachment, time.Time, []model.HistoryEntry,
) (*model.Attachment, error) {
	return nil, errors.New("the connection is gone")
}

// A message's files are written with its article, whether it opens a ticket or
// answers one, and the history names them. Written after it one by one, a
// failure on the way left the article behind, and the message read again was
// known by then: its files were lost, and nobody was told.
func TestAMessagesFilesAreWrittenWithItsArticle(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.serviceOver(fragile{f.repo})

	opening := mailFrom("carl@example.com", "m1@example.com", "Printer jams")
	opening.Files = []model.InboundFile{
		{Name: "photo.jpg", ContentType: "image/jpeg", Content: []byte("jpeg")}, {Name: "empty.txt", ContentType: "text/plain"},
	}

	answer := mailFrom("carl@example.com", "m2@example.com", "Re: Printer jams")
	answer.InReplyTo = opening.MessageID
	answer.Files = []model.InboundFile{{Name: "jam.log", ContentType: "text/plain", Content: []byte("page 3")}}

	for _, mail := range []*model.InboundMail{opening, answer} {
		if outcome, err := tickets.Receive(ctx, mail, f.desk.ID, nil); err != nil {
			t.Fatalf("the message %q answered %q, %v; want it written with its file", mail.Subject, outcome, err)
		}
	}

	ticket := onlyTicket(t, f)
	articles, _ := f.repo.Articles(ctx, ticket.ID)
	files, _ := f.repo.Attachments(ctx, ticket.ID)

	if len(articles) != 2 || len(files) != 2 || files[0].Filename != "photo.jpg" || files[0].ArticleID != articles[0].ID ||
		files[1].Filename != "jam.log" || files[1].ArticleID != articles[1].ID {
		t.Fatalf("%d articles were written and the files %+v; want the photo with the first and the log with the answer",
			len(articles), files)
	}

	history, _ := f.repo.History(ctx, ticket.ID)

	var named []string

	for _, entry := range history {
		if entry.Event == model.HistoryAttachment && entry.Actor == model.SenderCustomer && entry.TicketID == ticket.ID {
			named = append(named, entry.NewValue)
		}
	}

	if !slices.Contains(named, "photo.jpg") || !slices.Contains(named, "jam.log") || len(named) != 2 {
		t.Errorf("the history names the files %q; want each the customer sent, once", named)
	}
}

// An answer lands in the ticket it answers - by the id it replies to, or by
// the number behind the hook in its subject - and opens a waiting ticket again,
// as an answer in the portal does. A long number without the hook is not read
// as a ticket's.
func TestAnAnswerByMailLandsInTheTicketItAnswers(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	if _, err := f.tickets.Receive(ctx, mailFrom("carl@example.com", "m1@example.com", "Printer jams"), f.desk.ID, nil); err != nil {
		t.Fatal(err)
	}

	ticket := onlyTicket(t, f)

	until := time.Now().Add(48 * time.Hour)
	if _, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
		StateID: &f.states["pending-reminder"].ID, PendingUntil: &until,
	}); err != nil {
		t.Fatal(err)
	}

	reply := mailFrom("carl@example.com", "m2@example.com", "Re: Printer jams")
	reply.InReplyTo = "m1@example.com"

	if outcome, err := f.tickets.Receive(ctx, reply, f.desk.ID, nil); err != nil || outcome != service.MailAnswered {
		t.Fatalf("the reply answered %q, %v; want it to land in its ticket", outcome, err)
	}

	if read, _ := f.repo.GetByID(ctx, ticket.ID); read.StateID != f.states["open"].ID {
		t.Errorf("after the customer's answer the ticket is in state %d, want it open again", read.StateID)
	}

	hooked := mailFrom("carl@example.com", "m3@example.com", "AW: [Ticket#"+ticket.Number+"] Printer jams")
	if outcome, err := f.tickets.Receive(ctx, hooked, f.desk.ID, nil); err != nil || outcome != service.MailAnswered {
		t.Errorf("a message with the number behind the hook answered %q, %v", outcome, err)
	}

	if articles, _ := f.repo.Articles(ctx, ticket.ID); len(articles) != 3 {
		t.Errorf("the ticket holds %d articles, want the message and both answers", len(articles))
	}

	loose := mailFrom("carl@example.com", "m4@example.com", "Invoice "+ticket.Number)
	if outcome, err := f.tickets.Receive(ctx, loose, f.desk.ID, nil); err != nil || outcome != service.MailOpened {
		t.Errorf("a number without the hook answered %q, %v; want a ticket of its own", outcome, err)
	}
}

// A message written to a system address opens its ticket in the queue the
// address takes mail into, found by its To and else by its Cc, whichever
// mailbox it came through. An address taking mail into a queue that takes no
// tickets any more, a retired address and one naming no queue leave it to the
// mailbox's queue; and a message from any system address, a retired one too, is
// the installation's own and is not written.
func TestAMessageLandsInTheQueueItWasWrittenTo(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	billing, _ := f.queues.Save(ctx, &model.Queue{Name: "Billing", FollowUp: model.FollowUpReopen, Valid: true})
	oldBilling, _ := f.queues.Save(ctx, &model.Queue{Name: "Old billing", FollowUp: model.FollowUpReopen})

	for _, address := range []*model.SystemAddress{
		{Address: "billing@example.com", QueueID: &billing.ID, Valid: true},
		{Address: "old@example.com", QueueID: &oldBilling.ID, Valid: true},
		{Address: "retired@example.com", QueueID: &billing.ID},
		{Address: "general@example.com", Valid: true},
	} {
		if _, err := f.addresses.Save(ctx, address); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name   string
		to, cc string
		want   *model.Queue
	}{
		{"written to the billing address", "BILLING@example.com", "", billing},
		{"copied to the billing address", "carl.friend@example.com", "billing@example.com", billing},
		{"written to a retired queue's address", "old@example.com", "", f.desk},
		{"written to a retired address", "retired@example.com", "", f.desk},
		{"written to an address naming no queue", "general@example.com", "", f.desk},
	} {
		mail := mailFrom("carl@example.com", tc.name+"@example.com", tc.name)
		mail.To = []model.MailAddress{{Address: tc.to}}
		if tc.cc != "" {
			mail.Cc = []model.MailAddress{{Address: tc.cc}}
		}

		if outcome, err := f.tickets.Receive(ctx, mail, f.desk.ID, nil); err != nil || outcome != service.MailOpened {
			t.Fatalf("a message %s answered %q, %v; want a ticket opened", tc.name, outcome, err)
		}

		article, err := f.repo.ArticleByMessageID(ctx, mail.MessageID)
		if err != nil {
			t.Fatal(err)
		}

		if ticket, err := f.repo.GetByID(ctx, article.TicketID); err != nil || ticket.QueueID != tc.want.ID {
			t.Errorf("a message %s opened its ticket in queue %d (%v), want %q", tc.name, ticket.QueueID, err, tc.want.Name)
		}
	}

	for _, from := range []string{"Billing@example.com", "retired@example.com"} {
		own := mailFrom(from, "loop-"+from, "Automatic reply")
		if outcome, err := f.tickets.Receive(ctx, own, f.desk.ID, nil); err != nil || outcome != service.MailOwn {
			t.Errorf("a message from the system address %s answered %q, %v; want it left", from, outcome, err)
		}
	}
}

// A message is written once however often it is fetched, one from the
// installation's own address is not written at all, and a mailbox whose queue
// is retired is refused rather than filling a queue nobody works in.
func TestAMessageIsWrittenOnceAndNeverFromItself(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	mail := mailFrom("carl@example.com", "m1@example.com", "Printer jams")

	if _, err := f.tickets.Receive(ctx, mail, f.desk.ID, nil); err != nil {
		t.Fatal(err)
	}

	if outcome, err := f.tickets.Receive(ctx, mail, f.desk.ID, nil); err != nil || outcome != service.MailKnown {
		t.Errorf("the same message again answered %q, %v; want it known", outcome, err)
	}

	own := mailFrom("Desk@example.com", "m2@example.com", "Automatic reply")
	if outcome, err := f.tickets.Receive(ctx, own, f.desk.ID, []string{"desk@example.com"}); err != nil ||
		outcome != service.MailOwn {
		t.Errorf("a message from the desk's own address answered %q, %v; want it left", outcome, err)
	}

	onlyTicket(t, f)

	retired, _ := f.queues.Save(ctx, &model.Queue{Name: "Closed desk", FollowUp: model.FollowUpReopen})
	if _, err := f.tickets.Receive(ctx, mailFrom("carl@example.com", "m3@example.com", "Hello"), retired.ID, nil); errorCode(err) != "queueRetired" {
		t.Errorf("a message for a retired queue answered %v, want it refused", err)
	}

	cut := mailFrom("carl@example.com", "m4@example.com", "A log")
	cut.Cut = []string{"text", "huge.zip"}

	if _, err := f.tickets.Receive(ctx, cut, f.desk.ID, nil); err != nil {
		t.Fatal(err)
	}

	article, err := f.repo.ArticleByMessageID(ctx, "m4@example.com")
	if err != nil || !strings.HasSuffix(article.Body, "text, huge.zip: ✂") {
		t.Errorf("a message with parts cut was written as %v (%v); want what was cut named at its end", article, err)
	}
}
