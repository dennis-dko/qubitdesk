package service_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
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

// An answer by mail to a finished ticket whose queue takes none is answered with
// the queue's rejection: by mail to the sender alone, as the application's
// answer to their message, its placeholders filled, kept in the finished
// ticket, which stays as it is - and the message counts as dealt with rather
// than as one that could not be taken in. Where the queue has no rejection, or
// a program wrote the answer, it is refused as before, for somebody to look at.
func TestAnAnswerToAFinishedTicketIsToldItIsRejected(t *testing.T) {
	ctx := context.Background()
	f, tickets := receipting(t)

	if _, err := tickets.Receive(ctx, mailFrom("carl@example.com", "m1@example.com", "Printer jams"), f.desk.ID,
		nil); err != nil {
		t.Fatal(err)
	}

	ticket := onlyTicket(t, f)
	if _, err := tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
		StateID: &f.states["closed"].ID,
	}); err != nil {
		t.Fatal(err)
	}

	f.desk.FollowUp = model.FollowUpReject
	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	late := func(id string, automatic bool) *model.InboundMail {
		answer := mailFrom("carl@example.com", id, "Re: Printer jams")
		answer.InReplyTo = "m1@example.com"
		answer.Automatic = automatic

		return answer
	}

	if _, err := tickets.Receive(ctx, late("m2@example.com", false), f.desk.ID, nil); errorCode(err) != "followUpRejected" {
		t.Errorf("an answer to a finished ticket in a queue with no rejection answered %v, want it refused", err)
	}

	f.desk.FollowUpRejection = "Ticket <QBD_TICKET_Number> is closed - please write a new message."
	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	if outcome, err := tickets.Receive(ctx, late("m3@example.com", false), f.desk.ID, nil); err != nil ||
		outcome != service.MailRejected {
		t.Fatalf("an answer to a finished ticket answered %q, %v; want it rejected and told so", outcome, err)
	}

	sent := receiptsOf(t, f, ticket.ID)
	rejection := sent[len(sent)-1]

	if len(sent) != 2 || rejection.To != "carl@example.com" || rejection.InReplyTo != "m3@example.com" ||
		rejection.Subject != "Re: Printer jams [Ticket#"+ticket.Number+"]" ||
		rejection.Body != "Ticket "+ticket.Number+" is closed - please write a new message." {
		t.Errorf("the ticket holds %d messages the application sent, the last %+v; want the receipt and the "+
			"rejection to Carl, answering his late message", len(sent), rejection)
	}

	if now, _ := f.repo.GetByID(ctx, ticket.ID); now.StateID != f.states["closed"].ID {
		t.Errorf("the rejected answer moved the ticket to state %d", now.StateID)
	}

	if articles, _ := f.repo.Articles(ctx, ticket.ID); len(articles) != 3 {
		t.Errorf("the ticket holds %d articles; want the opening, the receipt and the rejection, and no answer",
			len(articles))
	}

	if _, err := tickets.Receive(ctx, late("m4@example.com", true), f.desk.ID, nil); errorCode(err) != "followUpRejected" ||
		len(receiptsOf(t, f, ticket.ID)) != 2 {
		t.Errorf("an absence reply to a finished ticket answered %v; want it refused and told nothing", err)
	}
}
