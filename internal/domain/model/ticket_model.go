package model

import "time"

// Ticket is one request somebody made of the service desk, and what has become
// of it. What it is sorted by - its queue, state, priority and type - are rows an
// installation keeps, referred to here by id.
type Ticket struct {
	ID uint

	// Number is what people quote: the day the ticket was opened, in the
	// installation's zone, and its id, so it is unique and sorts by age.
	Number string

	Title      string
	QueueID    uint
	StateID    uint
	PriorityID uint
	TypeID     uint

	// OwnerID is the agent working the ticket, ResponsibleID the one answerable
	// for it; either may be nobody, and an erased account leaves both empty
	// rather than taking the ticket with it.
	OwnerID       *uint
	ResponsibleID *uint

	// ContactID is who the ticket is for, and OrganisationID the company it is
	// for - the contact's own unless the ticket says otherwise. Either may be
	// nobody, and a deleted contact leaves the ticket naming nobody.
	ContactID      *uint
	OrganisationID *uint

	// Locked keeps the ticket to its owner, so two agents do not answer it at
	// once. LockedAt is when it was locked, or last answered for the customer to
	// see while it was: what the queue's unlock time is counted from.
	Locked   bool
	LockedAt *time.Time

	// Channel is how the ticket arrived.
	Channel Channel

	// CreatedBy is the account that opened the ticket, an id without a key: it
	// names nobody once that account is gone.
	CreatedBy *uint

	// MergedInto is the ticket this one was merged into, once it was: its
	// articles, the time noted on it and its watchers went there. An id without
	// a key, like CreatedBy, because a merged ticket is the record of a merge and
	// outlives the ticket it names.
	MergedInto *uint

	CreatedAt time.Time
	UpdatedAt time.Time

	// ClosedAt is when the ticket last entered a finished state; empty while it
	// is not in one.
	ClosedAt *time.Time

	// PendingUntil is the moment a ticket in a pending state waits for; empty in
	// every other state.
	PendingUntil *time.Time

	// RemindedAt is when a ticket waiting in a pending-reminder state was last
	// reminded of: written by the housekeeping alone, never by a change, so
	// that a change carrying a ticket read before cannot put an older one back.
	RemindedAt *time.Time

	// Escalations are the service level's warnings and overruns the agents
	// around the ticket were told of, each with the moment its promise was due
	// when they were: written by the housekeeping alone, like RemindedAt, so
	// that each is told once for every moment a promise falls due.
	Escalations map[TicketEvent]time.Time

	// Fields are the values of the ticket's dynamic fields, by field, as read
	// with the ticket. FieldChanges are the fields a write changes and the
	// values each then holds - none for a field cleared - written with the
	// ticket in its transaction; nil changes none.
	Fields       map[uint][]string
	FieldChanges map[uint][]string

	// ServiceLevelID is the service level the ticket is owed, where it has one;
	// the moments below are counted from its opening in the level's calendar,
	// and are empty for a promise the level does not make.
	ServiceLevelID *uint

	// FirstResponseDue is when the first answer is owed, and FirstResponseAt
	// when one was given: the first article of an agent the customer sees.
	FirstResponseDue *time.Time
	FirstResponseAt  *time.Time

	// SolutionDue is when the ticket is owed a finished state.
	SolutionDue *time.Time

	// UpdateDue is when the next answer is owed - the time between answers its
	// service level promises, counted from UpdateFrom - and empty while the
	// ticket waits or is finished, which nobody owes an answer in.
	UpdateDue *time.Time
}

// Escalated says whether a promise the ticket was made has run out unkept and is
// still owed: no first answer by its moment, no answer by the moment the next was
// owed, or not finished by its. A finished ticket is owed nothing any more, one
// finished without the customer having seen an answer included.
func (t Ticket) Escalated(now time.Time) bool {
	return t.ClosedAt == nil && ((t.FirstResponseDue != nil && t.FirstResponseAt == nil && now.After(*t.FirstResponseDue)) ||
		(t.UpdateDue != nil && now.After(*t.UpdateDue)) ||
		(t.SolutionDue != nil && now.After(*t.SolutionDue)))
}

// ResponseMetAt is when the promise of a first answer was met: with the first
// answer the customer saw, or with the ticket finished without one, which leaves
// nobody waiting for it. Nil while the answer is still owed.
func (t Ticket) ResponseMetAt() *time.Time {
	if t.FirstResponseAt != nil {
		return t.FirstResponseAt
	}

	return t.ClosedAt
}

// UpdateFrom is the moment the time between answers is counted from, read from
// a ticket's articles oldest first: the customer's first article since the last
// answer they were shown, or that answer where the agent wrote last. A note
// nobody outside saw and what the application wrote count for neither, and a
// ticket with neither counts from its opening.
//
// From the customer's first article of the run rather than their last, because
// writing again while waiting is not a reason to be owed an answer later.
func UpdateFrom(articles []*Article, opened time.Time) time.Time {
	from, customerSince := opened, false

	for i := len(articles) - 1; i >= 0; i-- {
		article := articles[i]

		if !article.CustomerVisible {
			continue
		}

		switch article.Sender {
		case SenderCustomer:
			from, customerSince = article.CreatedAt, true
		case SenderAgent:
			if customerSince {
				return from
			}

			return article.CreatedAt
		}
	}

	return from
}

// Channel is how something reached the service desk: a ticket's first contact,
// or one article of it.
type Channel string

const (
	// ChannelNote is written by an agent and reached nobody outside.
	ChannelNote Channel = "note"

	// ChannelPhone is a call an agent wrote down.
	ChannelPhone Channel = "phone"

	// ChannelWeb is what a customer wrote in the portal.
	ChannelWeb Channel = "web"

	// ChannelEmail is a message that arrived through a mailbox, or left by mail.
	ChannelEmail Channel = "email"
)

// AgentChannels lists the channels an agent opens a ticket in by hand. Mail
// arrives through the mailboxes, and the portal is the customer's, so neither
// is chosen on the staff side.
func AgentChannels() []Channel {
	return []Channel{ChannelNote, ChannelPhone}
}

// ArticleChannels lists the channels an agent writes an article in: those a
// ticket is opened in, and an answer that leaves by mail.
func ArticleChannels() []Channel {
	return append(AgentChannels(), ChannelEmail)
}

// Channels lists every channel there is: those an agent writes in, and the
// portal's.
func Channels() []Channel {
	return append(ArticleChannels(), ChannelWeb)
}

// Sender is who an article came from, or who did something to a ticket.
type Sender string

// The senders so far: somebody on the staff side, the customer the ticket is
// for, writing in the portal, and the application itself - its scheduler moving
// a ticket whose wait is over, or freeing a lock that has run its time.
const (
	SenderAgent    Sender = "agent"
	SenderCustomer Sender = "customer"
	SenderSystem   Sender = "system"
)

// Senders lists every sender there is.
func Senders() []Sender {
	return []Sender{SenderAgent, SenderCustomer, SenderSystem}
}

// Reopening is what a customer's answer does to a ticket that waits or is
// finished: it moves it from the state the answer found it in to the one it is
// open in again, with the line of history saying so.
type Reopening struct {
	From    uint
	To      uint
	History HistoryEntry
}

// Relocking is what a customer's answer does to a ticket's lock: it locks the
// ticket for its owner again, or frees it, with the line of history saying so.
// OwnerID is the owner the answer found the ticket with.
type Relocking struct {
	OwnerID uint
	Locked  bool
	History HistoryEntry
}

// Article is one thing written in a ticket: a note, a call, a message.
type Article struct {
	ID       uint
	TicketID uint
	Sender   Sender
	Channel  Channel

	// CustomerVisible says whether the customer is shown the article in the
	// portal; an internal note is not.
	CustomerVisible bool

	Subject string
	Body    string
	// BodyHTML is Body as somebody formatted it, in the markup richtext writes;
	// empty where words are all there is to it.
	BodyHTML string

	// AuthorID is the account that wrote the article, an id without a key, for
	// the reason a ticket's creator is.
	AuthorID *uint

	// ContactID is the contact a customer's article came from, an id without a
	// key for the same reason.
	ContactID *uint

	// From, To and Cc are the addresses a message was written from and to, as
	// its header had them; empty for an article written here.
	From string
	To   string
	Cc   string

	// MessageID is a message's own and InReplyTo the one it answered, kept so
	// that an answer arriving weeks later finds the ticket it answers, and so
	// that the same message fetched twice is written once.
	MessageID string
	InReplyTo string

	// Sending is how an article written to go out by mail goes out, and how far
	// that has come; none for an article that goes nowhere.
	Sending *ArticleSending

	// Minutes is the time noted with the article, zero where none was; read back
	// where a ticket's articles are.
	Minutes int

	// Files are the files an article is written with, kept with it in the
	// transaction that writes it, so that an answer by mail never goes out
	// without them. Written only: an article read back names its files through
	// the ticket's attachments.
	Files []*Attachment

	CreatedAt time.Time
}

// TimeEntry is time somebody worked on a ticket, noted once, with the article it
// was noted with where there was one. A ticket's total is the sum of these.
type TimeEntry struct {
	ID        uint
	TicketID  uint
	ArticleID *uint
	Minutes   int
	CreatedBy *uint
	CreatedAt time.Time
}

// HistoryEntry is one thing that happened to a ticket: who did it, what changed,
// and from what to what - each written as it was called at the time, because the
// history describes that moment and a value renamed since did not have its new
// name then.
type HistoryEntry struct {
	ID       uint
	TicketID uint
	At       time.Time

	// Actor is who did it, ActorID which account where it was somebody on the
	// staff side - an id without a key, for the reason a ticket's creator is.
	Actor   Sender
	ActorID *uint

	Event    HistoryEvent
	OldValue string
	NewValue string
}

// HistoryEvent is the kind of thing that happened to a ticket.
type HistoryEvent string

// The kinds of thing that happen to a ticket, each stored as its value.
const (
	HistoryCreated      HistoryEvent = "created"
	HistoryTitle        HistoryEvent = "title"
	HistoryQueue        HistoryEvent = "queue"
	HistoryState        HistoryEvent = "state"
	HistoryPriority     HistoryEvent = "priority"
	HistoryType         HistoryEvent = "type"
	HistoryOwner        HistoryEvent = "owner"
	HistoryResponsible  HistoryEvent = "responsible"
	HistoryContact      HistoryEvent = "contact"
	HistoryOrganisation HistoryEvent = "organisation"
	HistoryLock         HistoryEvent = "lock"
	HistoryPending      HistoryEvent = "pending"
	HistoryArticle      HistoryEvent = "article"
	HistoryTime         HistoryEvent = "time"
	HistoryAttachment   HistoryEvent = "attachment"
	HistoryServiceLevel HistoryEvent = "sla"
	HistoryMerged       HistoryEvent = "merged"

	// HistoryField is a dynamic field changed, each value written with its
	// field's label as the field was called then.
	HistoryField HistoryEvent = "field"
)

// HistoryEvents lists every kind of thing that happens to a ticket, which is
// what the interface has a sentence for.
func HistoryEvents() []HistoryEvent {
	return []HistoryEvent{
		HistoryCreated, HistoryTitle, HistoryQueue, HistoryState, HistoryPriority, HistoryType,
		HistoryOwner, HistoryResponsible, HistoryContact, HistoryOrganisation, HistoryLock, HistoryPending,
		HistoryArticle, HistoryTime, HistoryAttachment, HistoryServiceLevel, HistoryMerged, HistoryField,
	}
}

// OpeningHistory is what the history says of a ticket opened with its first
// article: that it was opened, and each file that came beside what the article says.
func OpeningHistory(ticketID uint, ticket *Ticket, first *Article) []HistoryEntry {
	opened := HistoryEntry{
		TicketID: ticketID, At: ticket.CreatedAt, Actor: first.Sender, ActorID: ticket.CreatedBy,
		Event: HistoryCreated, NewValue: ticket.Title,
	}

	entries := []HistoryEntry{opened}

	for _, file := range first.FilesBeside() {
		opened.Event, opened.NewValue = HistoryAttachment, file.Filename
		entries = append(entries, opened)
	}

	return entries
}

// MaxTicketTitleLength covers tickets.title, VARCHAR(255).
const MaxTicketTitleLength = 255

// MaxArticleMinutes bounds the time noted with one article. Chosen rather than
// derived: a working day is the most one note can honestly say, and a typo of
// an extra digit is caught here rather than in somebody's invoice.
const MaxArticleMinutes = 24 * 60
