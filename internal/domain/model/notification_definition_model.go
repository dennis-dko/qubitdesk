package model

import "slices"

// NotificationDefinition is what the installation tells the agents around a
// ticket when something happens to it: the events it is sent on, the tickets it
// is about, who is told, and what each is told in their language. A retired one
// tells nobody.
type NotificationDefinition struct {
	ID          uint
	Name        string
	Description string
	Valid       bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
	Events        []TicketEvent

	// Filter is the tickets it is about; asking nothing is every ticket, which a
	// notification may be where a job may not, because telling somebody about a
	// ticket changes nothing in it.
	Filter TicketFilter

	// Articles narrow it to a change that wrote an article they take - who
	// wrote it, on which channel, whether the customer sees it - so that a
	// customer's answer can be told apart from an agent's internal note, both
	// an article written. Naming nothing is every change, whether it wrote an
	// article or not.
	Articles ArticleCriteria

	Recipients []NotificationRecipient

	// OncePerDay tells each recipient about one ticket once a day at most.
	OncePerDay bool

	// Optional lets an agent switch it off for themselves; one that is not
	// optional reaches everybody it names.
	Optional bool

	// ByMail sends it to each recipient's address as well, beside the screen
	// and the browsers.
	ByMail bool

	// DespiteOutOfOffice tells a recipient who is away as well. Without it they
	// are passed over until they are back; their substitute is told either way.
	DespiteOutOfOffice bool

	Messages []NotificationMessage
}

// ArticleCriteria are the articles a notification is about: the senders and
// channels it names - any where it names none - and whether the customer sees
// them, either way where nil.
type ArticleCriteria struct {
	Senders         []Sender
	Channels        []Channel
	CustomerVisible *bool
}

// Empty says whether the criteria name nothing, and so take every change.
func (c ArticleCriteria) Empty() bool {
	return len(c.Senders) == 0 && len(c.Channels) == 0 && c.CustomerVisible == nil
}

// Matches says whether a change that wrote article - nil for one that wrote
// none - is one the criteria take: any change where they name nothing, and
// otherwise only one whose article they take.
func (c ArticleCriteria) Matches(article *Article) bool {
	if c.Empty() {
		return true
	}

	if article == nil {
		return false
	}

	return (len(c.Senders) == 0 || slices.Contains(c.Senders, article.Sender)) &&
		(len(c.Channels) == 0 || slices.Contains(c.Channels, article.Channel)) &&
		(c.CustomerVisible == nil || *c.CustomerVisible == article.CustomerVisible)
}

// NotificationRecipient is who a notification is sent to: the agent who owns
// the ticket, the one responsible for it, those watching it, those who chose
// its queue as one of theirs, and those whose role works in or reads its queue.
type NotificationRecipient string

// The recipients a notification can name.
const (
	RecipientOwner       NotificationRecipient = "AgentOwner"
	RecipientResponsible NotificationRecipient = "AgentResponsible"
	RecipientWatcher     NotificationRecipient = "AgentWatcher"
	RecipientMyQueues    NotificationRecipient = "AgentMyQueues"
	RecipientWriters     NotificationRecipient = "AgentWritePermissions"
	RecipientReaders     NotificationRecipient = "AgentReadPermissions"
)

// NotificationRecipients are every recipient a notification can name, in the
// order a form offers them.
func NotificationRecipients() []NotificationRecipient {
	return []NotificationRecipient{
		RecipientOwner, RecipientResponsible, RecipientWatcher, RecipientMyQueues, RecipientWriters, RecipientReaders,
	}
}

// NotificationMessage is what a notification says to a recipient who reads one
// language: a subject and a text, each of which may carry QubitDesk's placeholders
// for the ticket it is about.
type NotificationMessage struct {
	Language string
	Subject  string
	Body     string
	// BodyHTML is Body as somebody formatted it, in the markup richtext writes;
	// empty where words are all there is to it.
	BodyHTML string
}

// MessageFor is the message a recipient reading language is sent: theirs, or
// the English, or the first there is.
func (n NotificationDefinition) MessageFor(language string) NotificationMessage {
	for _, wanted := range []string{language, LanguageEnglish} {
		if at := slices.IndexFunc(n.Messages, func(m NotificationMessage) bool { return m.Language == wanted }); at >= 0 {
			return n.Messages[at]
		}
	}

	if len(n.Messages) == 0 {
		return NotificationMessage{}
	}

	return n.Messages[0]
}

// MaxNotificationBodyLength bounds what a notification says. Chosen rather than
// derived, as MaxMacroTextLength is: a notification is a paragraph pointing at a
// ticket, not the ticket.
const MaxNotificationBodyLength = 10000
