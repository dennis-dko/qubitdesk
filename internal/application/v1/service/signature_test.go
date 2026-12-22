package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An answer by mail is signed with its queue's signature: its placeholders
// filled for the ticket, for the agent writing - their first and last name -
// and for the queue, one naming nothing written as a dash. A queue without a signature signs nothing, and a ticket
// the caller may not read is not found. A text module fills the same
// placeholders.
func TestAnAnswerIsSignedWithItsQueuesSignature(t *testing.T) {
	ctx := context.Background()
	f := newTemplating(t)

	f.desk.Signature = "Kind regards\n<QBD_CURRENT_UserFirstname> <QBD_CURRENT_UserLastname>, &lt;QBD_CURRENT_Email&gt;\n" +
		"<QBD_QUEUE_Name> <QBD_QUEUE_SystemAddress> - <QBD_TICKET_Number> <QBD_CURRENT_Shoesize>"
	f.sendFrom(t, f.desk, "desk@example.com", "Service Desk")

	printer := f.open(t, f.agent, f.desk, "Printer")

	signed, markup, err := f.templates.Signature(ctx, f.agent, printer.ID)
	if err != nil {
		t.Fatal(err)
	}

	want := "Kind regards\nAgnes Agent, agent@example.com\n" +
		"Service Desk Service Desk <desk@example.com> - " + printer.Number + " -"
	if signed != want || markup != "" {
		t.Errorf("the answer is signed\n%q and %q\nwant\n%q, which nobody formatted", signed, markup, want)
	}

	unsigned := f.open(t, f.admin, f.readOnly, "Invoice")
	if signed, markup, err := f.templates.Signature(ctx, f.agent, unsigned.ID); err != nil || signed+markup != "" {
		t.Errorf("a queue without a signature signs %q (%v), want nothing", signed, err)
	}

	board := f.open(t, f.admin, f.hidden, "Board meeting")
	if _, _, err := f.templates.Signature(ctx, f.agent, board.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("the signature of a ticket the agent does not reach was answered %v", err)
	}

	f.make(t, command.ResponseTemplateCommand{Name: ptr("Thanks"), Body: ptr("Thanks, <QBD_CURRENT_UserFirstname>.")})

	if offered, err := f.templates.ForTicket(ctx, f.agent, printer.ID); err != nil || len(offered) != 1 ||
		offered[0].Body != "Thanks, Agnes." {
		t.Errorf("the template reads %+v (%v); want the agent's first name filled", offered, err)
	}
}

// The agent writing is named as the contact their account hangs on divides
// their name - Ana Maria and da Silva, parts somebody gave - and, where the
// account hangs on none, as a contact divides a name that arrives whole, at its
// last space: a text signed for a customer never names its agent otherwise
// than the agent's own contact does.
func TestTheAgentWritingIsNamedAsTheirContactDividesTheName(t *testing.T) {
	ctx := context.Background()
	f := newTemplating(t)
	f.agent.User.Name = "Ana Maria da Silva"

	f.make(t, command.ResponseTemplateCommand{Name: ptr("Signed"),
		Body: ptr("<QBD_CURRENT_UserFirstname>|<QBD_CURRENT_UserLastname>")})

	printer := f.open(t, f.agent, f.desk, "Printer")

	named := func() string {
		t.Helper()

		offered, err := f.templates.ForTicket(ctx, f.agent, printer.ID)
		if err != nil || len(offered) != 1 {
			t.Fatalf("the agent is offered %+v (%v); want the one template", offered, err)
		}

		return offered[0].Body
	}

	if got := named(); got != "Ana Maria da|Silva" {
		t.Errorf("an agent on no contact is named %q; want the name divided at its last space", got)
	}

	if _, err := f.customers.Contacts.Save(ctx, &model.Contact{FirstName: "Ana Maria", LastName: "da Silva",
		Name: "Ana Maria da Silva", AccountID: &f.agent.User.ID, Valid: true}); err != nil {
		t.Fatal(err)
	}

	if got := named(); got != "Ana Maria|da Silva" {
		t.Errorf("an agent whose contact divides the name is named %q; want the contact's parts", got)
	}
}

// The agent writing can be named whole, which is how a text is signed for
// somebody with a name of one word: put together from a first and a last name,
// the line began with the gap the first name they do not have would fill.
func TestTheAgentWritingCanBeNamedWhole(t *testing.T) {
	ctx := context.Background()
	f := newTemplating(t)
	f.agent.User.Name = "Administrator"

	f.make(t, command.ResponseTemplateCommand{Name: ptr("Signed"),
		Body: ptr("<QBD_CURRENT_UserFullname>|<QBD_CURRENT_Fullname>")})

	offered, err := f.templates.ForTicket(ctx, f.agent, f.open(t, f.agent, f.desk, "Printer").ID)
	if err != nil || len(offered) != 1 || offered[0].Body != "Administrator|Administrator" {
		t.Errorf("the text reads %+v (%v); want the agent's whole name, twice", offered, err)
	}
}
