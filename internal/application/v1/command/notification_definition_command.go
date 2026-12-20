package command

// NotificationDefinitionCommand creates or changes a notification. On a change
// an absent field stays as it was, and Events, Criteria, Articles, Recipients
// and Messages, where sent, take the place of what the notification had.
type NotificationDefinitionCommand struct {
	Name        *string
	Description *string
	Valid       *bool
	Events      *[]string
	Criteria    *JobCriteriaCommand
	Articles    *ArticleCriteriaCommand
	Recipients  *[]string
	OncePerDay  *bool
	Optional    *bool
	ByMail      *bool
	Messages    *[]NotificationMessageCommand
}

// ArticleCriteriaCommand is the articles a notification is about, as they were
// sent: senders and channels by name, and whether the customer sees them.
type ArticleCriteriaCommand struct {
	Senders         []string
	Channels        []string
	CustomerVisible *bool
}

// NotificationMessageCommand is what a notification says in one language, as
// it was sent.
type NotificationMessageCommand struct {
	Language string
	Subject  string
	Body     string
}
