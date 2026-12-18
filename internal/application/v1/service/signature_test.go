package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An answer by mail is signed with its queue's signature: its placeholders
// filled for the ticket, for the agent writing - their first and last name, the
// first word of their name and the rest - and for the queue, one naming nothing
// written as a dash. A queue without a signature signs nothing, and a ticket
// the caller may not read is not found. An answer template fills the same
// placeholders.
func TestAnAnswerIsSignedWithItsQueuesSignature(t *testing.T) {
	ctx := context.Background()
	f := newTemplating(t)

	f.desk.Signature = "Kind regards\n<QBD_CURRENT_UserFirstname> <QBD_CURRENT_UserLastname>, &lt;QBD_CURRENT_Email&gt;\n" +
		"<QBD_QUEUE_Name> <QBD_QUEUE_SystemAddress> - <QBD_TICKET_Number> <QBD_CURRENT_Shoesize>"
	f.desk.Email = "desk@example.com"

	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	printer := f.open(t, f.agent, f.desk, "Printer")

	signed, err := f.templates.Signature(ctx, f.agent, printer.ID)
	if err != nil {
		t.Fatal(err)
	}

	want := "Kind regards\nAgnes Agent, agent@example.com\n" +
		"Service Desk Service Desk <desk@example.com> - " + printer.Number + " -"
	if signed != want {
		t.Errorf("the answer is signed\n%q\nwant\n%q", signed, want)
	}

	unsigned := f.open(t, f.admin, f.readOnly, "Invoice")
	if signed, err := f.templates.Signature(ctx, f.agent, unsigned.ID); err != nil || signed != "" {
		t.Errorf("a queue without a signature signs %q (%v), want nothing", signed, err)
	}

	board := f.open(t, f.admin, f.hidden, "Board meeting")
	if _, err := f.templates.Signature(ctx, f.agent, board.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("the signature of a ticket the agent does not reach was answered %v", err)
	}

	f.make(t, command.ResponseTemplateCommand{Name: ptr("Thanks"), Body: ptr("Thanks, <QBD_CURRENT_UserFirstname>.")})

	if offered, err := f.templates.ForTicket(ctx, f.agent, printer.ID); err != nil || len(offered) != 1 ||
		offered[0].Body != "Thanks, Agnes." {
		t.Errorf("the template reads %+v (%v); want the agent's first name filled", offered, err)
	}
}
