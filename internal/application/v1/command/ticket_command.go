package command

import "time"

// CreateTicketCommand opens a ticket with the article it starts from.
//
// The queue, the title and the body are the caller's to give. What a ticket is
// sorted by may be left out, and is then what a ticket starts with: the state
// new, the priority normal, the type unclassified.
type CreateTicketCommand struct {
	Title      *string
	QueueID    *uint
	StateID    *uint
	PriorityID *uint
	TypeID     *uint

	// PendingUntil is needed when the state is a pending one.
	PendingUntil *time.Time

	OwnerID       *uint
	ResponsibleID *uint

	// ContactID is who the ticket is for; OrganisationID is the contact's own
	// organisation unless it is given.
	ContactID      *uint
	OrganisationID *uint

	// ServiceLevelID is the service level the ticket is owed, where it is not
	// the one its queue starts tickets with.
	ServiceLevelID *uint

	// Fields are the values of the ticket's dynamic fields, by field name.
	Fields map[string][]string

	// The article the ticket starts from.
	ArticleContent
}

// ArticleContent is what an agent writes in an article: on which channel, whether
// the customer sees it, what it says, and the minutes worked for it.
type ArticleContent struct {
	Channel         *string
	CustomerVisible bool
	Subject         *string

	// Body is what it says in words and BodyHTML the same formatted; either is
	// enough.
	Body     *string
	BodyHTML *string

	Minutes int

	// Files are written with the article, in the transaction that writes it, so
	// that one refused leaves nothing of it behind. An answer by mail takes none
	// afterwards.
	Files []AttachedFile
}

// MergeTicketCommand folds a ticket into another: IntoID is the ticket it goes
// into, in a command of its own so that the two ids a merge takes cannot be
// handed over the wrong way round and merge the other ticket instead.
type MergeTicketCommand struct {
	IntoID uint
}

// UpdateTicketCommand changes a ticket; a nil field is left as it was.
//
// The owner and the responsible are emptiable, so their third state is said out
// loud, as the package says it has to be. The pending moment is not: it follows
// the state, kept while the ticket waits and dropped when it stops.
type UpdateTicketCommand struct {
	Title      *string
	QueueID    *uint
	StateID    *uint
	PriorityID *uint
	TypeID     *uint

	PendingUntil *time.Time

	OwnerID          *uint
	ClearOwner       bool
	ResponsibleID    *uint
	ClearResponsible bool

	// A contact newly given brings its organisation along unless one is given
	// too.
	ContactID         *uint
	ClearContact      bool
	OrganisationID    *uint
	ClearOrganisation bool

	// ServiceLevelID puts the ticket under another service level, counting what
	// it is owed afresh from its opening; ClearServiceLevel takes it off.
	ServiceLevelID    *uint
	ClearServiceLevel bool

	// Locked locks the ticket to its owner, or frees it. Locking a ticket
	// nobody owns makes the caller its owner.
	Locked *bool

	// Fields changes the dynamic fields it names, by field name, each to the
	// values given - none clears it; a field it does not name is left as it
	// was.
	Fields map[string][]string
}

// AttachedFile is a file as it arrived, with the name and the type it was sent
// under, which the ticket service makes plain before it keeps them.
type AttachedFile struct {
	Name string
	Type string

	// ContentID is what the text the file comes with calls it by, where it is a
	// picture standing in the text.
	ContentID string

	Content []byte
}

// AddArticleCommand writes an article in a ticket, with the time worked for it.
type AddArticleCommand struct {
	ArticleContent

	// To, Cc and Bcc are whom an answer by mail is for, comma separated; read
	// only where the channel is email.
	To  *string
	Cc  *string
	Bcc *string

	// Forwards names an article of the same ticket an answer by mail forwards:
	// its files go along, and the message answers nothing.
	Forwards *uint
}
