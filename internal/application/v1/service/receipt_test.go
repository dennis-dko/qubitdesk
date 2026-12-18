package service_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// receipting is the ticket fixture whose desk answers a message opening a
// ticket with a receipt, sent from the desk's address through a server.
func receipting(t *testing.T) (ticketFixture, *service.TicketApplicationService) {
	t.Helper()

	f := newTicketFixture(t)
	f.desk.AutoReply = "Thank you - your message is ticket <QBD_TICKET_Number> in <QBD_QUEUE_Name>."
	f.desk.Email = "desk@example.com"

	if _, err := f.queues.Update(context.Background(), f.desk); err != nil {
		t.Fatal(err)
	}

	return f, f.tickets.WithOutgoing(aServer)
}

// receiptsOf are the articles the application wrote into a ticket to go out by
// mail - its receipts.
func receiptsOf(t *testing.T, f ticketFixture, ticketID uint) []*model.Article {
	t.Helper()

	articles, err := f.repo.Articles(context.Background(), ticketID)
	if err != nil {
		t.Fatal(err)
	}

	var receipts []*model.Article

	for _, article := range articles {
		if article.Sender == model.SenderSystem && article.Sending != nil {
			receipts = append(receipts, article)
		}
	}

	return receipts
}

// A customer whose message by mail opens a ticket is answered with the queue's
// receipt: by mail to their address alone, under "Re:" and their subject with
// the ticket's number behind the hook, as the answer to their message, its
// placeholders filled for the ticket and the queue, waiting in the outbox. The
// application writes it, so it neither answers the ticket for its service
// level nor is it an answer the ticket owed.
func TestAMessageOpeningATicketIsAnsweredWithTheQueuesReceipt(t *testing.T) {
	ctx := context.Background()
	f, tickets := receipting(t)

	if outcome, err := tickets.Receive(ctx, mailFrom("Carl@Example.com", "m1@example.com", "Printer jams"),
		f.desk.ID, nil); err != nil || outcome != service.MailOpened {
		t.Fatalf("the message answered %q, %v; want a ticket opened", outcome, err)
	}

	ticket := onlyTicket(t, f)
	receipts := receiptsOf(t, f, ticket.ID)

	if len(receipts) != 1 {
		t.Fatalf("the ticket holds %d receipts, want one", len(receipts))
	}

	receipt := receipts[0]
	want := "Thank you - your message is ticket " + ticket.Number + " in Service Desk."

	if receipt.Channel != model.ChannelEmail || !receipt.CustomerVisible || receipt.To != "carl@example.com" ||
		receipt.Subject != "Re: Printer jams [Ticket#"+ticket.Number+"]" || receipt.InReplyTo != "m1@example.com" ||
		receipt.Body != want || receipt.Sending.State() != model.SendingWaiting {
		t.Errorf("the receipt reads %+v; want it to Carl alone, under Re: and the hook, answering his message: %q",
			receipt, want)
	}

	if ticket.FirstResponseAt != nil {
		t.Errorf("the receipt answered the ticket at %v; an answer the application writes answers nothing",
			ticket.FirstResponseAt)
	}
}

// No receipt answers a message a program wrote, an answer to a ticket that is
// there, a message to a queue that has no receipt, or anything while no server
// sends - and an address is sent no more than forty automatic messages a day,
// so that two help desks answering each other stop.
func TestAReceiptIsSentOnlyWhereItCannotBeginALoop(t *testing.T) {
	ctx := context.Background()
	f, tickets := receipting(t)

	receive := func(tickets *service.TicketApplicationService, mail *model.InboundMail, queueID uint) uint {
		t.Helper()

		if _, err := tickets.Receive(ctx, mail, queueID, nil); err != nil {
			t.Fatalf("receive %q: %v", mail.MessageID, err)
		}

		article, err := f.repo.ArticleByMessageID(ctx, mail.MessageID)
		if err != nil {
			t.Fatalf("the message %q was not written: %v", mail.MessageID, err)
		}

		return article.TicketID
	}

	absent := mailFrom("bot@example.com", "auto@example.com", "Out of office")
	absent.Automatic = true

	if opened := receive(tickets, absent, f.desk.ID); len(receiptsOf(t, f, opened)) != 0 {
		t.Error("a message a program wrote was answered with a receipt")
	}

	first := receive(tickets, mailFrom("carl@example.com", "m1@example.com", "Printer jams"), f.desk.ID)
	answer := mailFrom("carl@example.com", "m2@example.com", "Re: Printer jams")
	answer.InReplyTo = "m1@example.com"

	if receive(tickets, answer, f.desk.ID) != first || len(receiptsOf(t, f, first)) != 1 {
		t.Error("an answer to a ticket that is there was answered with a receipt")
	}

	// Written to no queue's address, so that it lands in the mailbox's queue.
	quiet := mailFrom("anna@example.com", "quiet@example.com", "Invoice")
	quiet.To = []model.MailAddress{{Address: "help@example.com"}}

	if opened := receive(tickets, quiet, f.readOnly.ID); len(receiptsOf(t, f, opened)) != 0 {
		t.Error("a queue without a receipt answered with one")
	}

	// WithOutgoing changes the service it is called on, so the server is taken
	// away and given back rather than asked of another service.
	tickets.WithOutgoing(func(context.Context) (model.OutgoingMail, error) { return model.OutgoingMail{}, nil })

	if opened := receive(tickets, mailFrom("anna@example.com", "unsent@example.com", "Scanner"), f.desk.ID); len(receiptsOf(t, f, opened)) != 0 {
		t.Error("an installation without a server answered with a receipt")
	}

	tickets.WithOutgoing(aServer)

	sent := 0

	for i := range model.MaxAutomaticMailsPerDay + 2 {
		opened := receive(tickets, mailFrom("loop@example.com", "loop"+strconv.Itoa(i)+"@example.com", "Ticket"), f.desk.ID)
		sent += len(receiptsOf(t, f, opened))
	}

	if sent != model.MaxAutomaticMailsPerDay {
		t.Errorf("an address writing %d times in a day was sent %d receipts, want %d",
			model.MaxAutomaticMailsPerDay+2, sent, model.MaxAutomaticMailsPerDay)
	}
}
