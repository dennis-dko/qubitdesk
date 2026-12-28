package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// openedMessages are what a notification about a new ticket says in the
// languages given, set up with it.
func openedMessages(messages ...command.NotificationMessageCommand) command.NotificationDefinitionCommand {
	return command.NotificationDefinitionCommand{
		Name: ptr("Opened"), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
		Messages: &messages,
	}
}

// What a notification says in a language is kept as it was formatted beside its
// words, and a language nobody formatted is its words alone.
func TestEachMessageOfANotificationIsKeptAsItWasFormatted(t *testing.T) {
	notifications, _ := newNotificationService(t)

	made, err := notifications.Create(context.Background(), openedMessages(
		command.NotificationMessageCommand{Language: "de", Subject: "Neu", BodyHTML: `<p onclick="x()">Ein <b>neues</b> Ticket.</p>`},
		command.NotificationMessageCommand{Language: "en", Subject: "New", Body: " A new ticket. "},
	))
	if err != nil {
		t.Fatal(err)
	}

	for i, want := range []model.NotificationMessage{
		{Language: "de", Subject: "Neu", Body: "Ein neues Ticket.", BodyHTML: "<p>Ein <strong>neues</strong> Ticket.</p>"},
		{Language: "en", Subject: "New", Body: "A new ticket."},
	} {
		if made.Messages[i] != want {
			t.Errorf("message %d is kept as %+v\nwant %+v", i+1, made.Messages[i], want)
		}
	}
}

// A formatted message that could not be sent as it says is refused with the
// messages: one that says nothing, one that says more than a notification may,
// and one whose words are another text's.
func TestAFormattedMessageThatCouldNotBeSentIsRefused(t *testing.T) {
	notifications, _ := newNotificationService(t)

	for name, sent := range map[string]command.NotificationMessageCommand{
		"nothing in it":    {BodyHTML: "<p><br></p>"},
		"too many words":   {BodyHTML: "<b>" + strings.Repeat("a", model.MaxNotificationBodyLength+1) + "</b>"},
		"words of another": {Body: "Bye", BodyHTML: "<b>Hello</b>"},
	} {
		sent.Language, sent.Subject = "en", "New"

		_, err := notifications.Create(context.Background(), openedMessages(sent))
		if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != "messages" {
			t.Errorf("a message with %s was answered %v; want the messages refused", name, err)
		}
	}
}

// Whoever is told reads what the notification says in their language formatted
// as it was set up, its placeholders filled in both of what it says and never
// with markup, because a ticket's title is somebody's words. A colleague covering
// for them is told for whom above it, in both as well.
func TestAnAgentIsToldAsTheNotificationIsFormatted(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.admin, n.desk, "<i>Printer</i>")

	if _, err := n.tickets.UpdateTicket(ctx, n.admin, printer.ID, command.UpdateTicketCommand{
		OwnerID: &n.agentUser.ID,
	}); err != nil {
		t.Fatal(err)
	}

	despite := true
	cmd := openedMessages(
		command.NotificationMessageCommand{Language: "en", Subject: "Answer", BodyHTML: `<p>In <b>&lt;QBD_TICKET_Title&gt;</b>.</p>`},
		command.NotificationMessageCommand{Language: "de", Subject: "Antwort", BodyHTML: `<ul><li>In &lt;QBD_TICKET_Title&gt;</li></ul>`},
	)
	cmd.Events, cmd.Recipients, cmd.DespiteOutOfOffice = &[]string{"ArticleCreate"}, &[]string{"AgentOwner"}, &despite
	n.define(t, cmd)

	n.agentUser.Name = "Agnes <Agent>"
	if err := n.users.SetIdentity(ctx, n.agentUser); err != nil {
		t.Fatal(err)
	}

	today := model.CalendarDay(*n.clock)

	if err := n.users.SetOutOfOffice(ctx, n.agentUser.ID,
		&model.OutOfOffice{Start: today, End: today, SubstituteID: &n.bob.ID}); err != nil {
		t.Fatal(err)
	}

	if _, err := n.tickets.AddArticle(ctx, n.admin, printer.ID, command.AddArticleCommand{Body: ptr("It works.")}); err != nil {
		t.Fatal(err)
	}

	for _, want := range []struct {
		user          *model.User
		words, markup string
	}{
		{n.agentUser, "In <i>Printer</i>.", "<p>In <strong>&lt;i&gt;Printer&lt;/i&gt;</strong>.</p>"},
		{n.bob, "Du vertrittst Agnes <Agent>.\n\n- In <i>Printer</i>",
			"<p>Du vertrittst Agnes &lt;Agent&gt;.</p><ul><li>In &lt;i&gt;Printer&lt;/i&gt;</li></ul>"},
	} {
		told, _, err := n.notifications.Mine(ctx, &service.Principal{User: want.user}, 0)
		if err != nil || len(told) != 1 {
			t.Fatalf("%s was told %+v (%v), want one notification", want.user.Name, told, err)
		}

		if told[0].Body != want.words || told[0].BodyHTML != want.markup {
			t.Errorf("%s was told %q and %q\nwant %q and %q", want.user.Name, told[0].Body, told[0].BodyHTML, want.words, want.markup)
		}
	}
}
