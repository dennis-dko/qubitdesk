package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// NotificationDefinitionCommand creates or changes a notification. On a change
// an absent field stays as it was, and Events, Filter, Articles, Recipients
// and Messages, where sent, take the place of what the notification had.
type NotificationDefinitionCommand struct {
	Name        *string
	Description *string
	Valid       *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity   *model.Validity
	Events     *[]string
	Filter     *TicketFilterCommand
	Articles   *ArticleCriteriaCommand
	Recipients *[]string
	OncePerDay *bool
	Optional   *bool
	ByMail     *bool
	Messages   *[]NotificationMessageCommand

	DespiteOutOfOffice *bool
}

// ArticleCriteriaCommand is the articles a notification is about, as they were
// sent: senders and channels by name, and whether the customer sees them.
type ArticleCriteriaCommand struct {
	Senders         []string
	Channels        []string
	CustomerVisible *bool
}

// NotificationMessageCommand is what a notification says in one language, as
// it was sent: its text in words, formatted, or both.
type NotificationMessageCommand struct {
	Language string
	Subject  string
	Body     string
	BodyHTML string
}
