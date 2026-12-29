package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// TicketRepository keeps the tickets and everything written in them. Every
// write that changes a ticket writes the history saying what changed in the same
// transaction, so the history cannot fall behind the ticket it describes.
type TicketRepository interface {
	// Create stores a new ticket, the article it was opened with, the time noted
	// with that article and the line of history saying it was opened, by the
	// article's sender - and its number, worked out by numberOf from the id the
	// row is given. One transaction, so nobody reads a ticket without a number or
	// without the article it was opened with.
	Create(ctx context.Context, ticket *model.Ticket, first *model.Article,
		numberOf func(id uint) string) (*model.Ticket, error)

	GetByID(ctx context.Context, id uint) (*model.Ticket, error)

	// List answers one page of the tickets a filter allows, the most recently
	// changed first, and how many it allows altogether.
	List(ctx context.Context, filter TicketFilter) ([]*model.Ticket, uint, error)

	// Count is how many tickets a filter allows, read without the tickets.
	Count(ctx context.Context, filter TicketFilter) (uint, error)

	// CountByQueue is how many tickets a filter allows in each queue, for the
	// queues that hold any.
	CountByQueue(ctx context.Context, filter TicketFilter) (map[uint]uint, error)

	// CountBy is how many tickets a filter allows for each value of one of
	// their fields, for the values any of them has; the tickets that have none
	// - nobody owns them - are counted under 0.
	CountBy(ctx context.Context, filter TicketFilter, by TicketBreakdown) (map[uint]uint, error)

	// Moments are the moments the tickets a filter allows had - opened, or
	// finished where they were - for counting them by the day each fell on.
	Moments(ctx context.Context, filter TicketFilter, moment TicketMoment) ([]time.Time, error)

	// Update stores what changed on a ticket, with the history saying so.
	Update(ctx context.Context, ticket *model.Ticket, history []model.HistoryEntry) (*model.Ticket, error)

	// Merge folds the ticket given into the one it names as MergedInto, in one
	// transaction: its articles, the time noted on
	// it, its watchers and its links go to the other, the two are linked as
	// parent and child by the account given, the ticket is written as given,
	// the other is noted as changed when the ticket was, and the history lines
	// of both are written.
	Merge(ctx context.Context, merged *model.Ticket, history []model.HistoryEntry, by *uint) error

	// AddArticle stores an article, the files it is written with, the time noted
	// with it and the history saying so, all or none of them, and marks the
	// ticket changed at the article's moment. The files are handed back with
	// their ids.
	// firstResponse is when the article answered the ticket for the first time
	// where it did; a ticket already answered keeps the moment it was.
	// renewsLock starts the time a locked ticket's lock runs for again, at the
	// article's moment; a ticket not locked has none to start. updateDue is when
	// the next answer is owed once the article is written, written with it.
	AddArticle(ctx context.Context, article *model.Article,
		history []model.HistoryEntry, firstResponse *time.Time, renewsLock bool,
		updateDue *time.Time) (*model.Article, error)

	// AddFollowUp stores a customer's answer with the history saying so, marks
	// the ticket changed at its moment and, where reopen is given, moves the
	// ticket into the state it names - only while the ticket is still in the
	// state the answer found it in, because somebody may have changed it since,
	// and then their change stands and only the answer is written. updateDue is
	// when the next answer is owed in the state the answer leaves the ticket in,
	// written where that state is the one it meant. lock is what the answer does
	// to the ticket's lock, done where that state is the one it meant too, and
	// only while the ticket is still the owner's it names and its lock still the
	// other way; one taken runs from the answer. It answers the history it
	// wrote, which says what came of the state and the lock.
	AddFollowUp(ctx context.Context, article *model.Article, history []model.HistoryEntry,
		reopen *model.Reopening, lock *model.Relocking,
		updateDue *time.Time) (*model.Article, []model.HistoryEntry, error)

	Articles(ctx context.Context, ticketID uint) ([]*model.Article, error)

	// GetByNumber finds a ticket by the number it is known by outside, which an
	// answer carries in its subject; not found where no ticket has it.
	GetByNumber(ctx context.Context, number string) (*model.Ticket, error)

	// ArticleByMessageID finds the article a message was written into, by the
	// message's own id; not found where none was.
	ArticleByMessageID(ctx context.Context, messageID string) (*model.Article, error)

	// AutomaticMailsTo counts the messages the application wrote by itself to
	// go out by mail to the address given since the moment given - an address
	// as an article written to it alone keeps it.
	AutomaticMailsTo(ctx context.Context, address string, since time.Time) (int, error)

	// AddAttachment stores a file with an article and the history saying so,
	// and marks the ticket changed at that moment.
	AddAttachment(ctx context.Context, attachment *model.Attachment, at time.Time,
		history []model.HistoryEntry) (*model.Attachment, error)

	// Attachments lists the files of a ticket's articles, without their content.
	Attachments(ctx context.Context, ticketID uint) ([]*model.Attachment, error)

	// Attachment reads one file with its content and the ticket it belongs to.
	Attachment(ctx context.Context, id uint) (*model.Attachment, error)
	History(ctx context.Context, ticketID uint) ([]model.HistoryEntry, error)

	// AccountedMinutes is the time noted on the ticket altogether.
	AccountedMinutes(ctx context.Context, ticketID uint) (int, error)

	// Delete removes a ticket and everything written in it or about it.
	Delete(ctx context.Context, id uint) error

	// PendingDue lists the tickets in one of the states whose waiting moment has
	// come by now.
	PendingDue(ctx context.Context, stateIDs []uint, now time.Time) ([]*model.Ticket, error)

	// LockedTickets lists the tickets that are locked.
	LockedTickets(ctx context.Context) ([]*model.Ticket, error)

	// Matching lists the ids of the tickets the filter takes, a promise judged
	// run out at now, the oldest first and at most limit of them. The filter is
	// resolved first: it asks a state's type as the states of that type.
	Matching(ctx context.Context, filter model.TicketFilter, now time.Time, limit int) ([]uint, error)

	// EndWait writes what the housekeeping changed on a ticket whose wait is
	// over - its state, when it finished, when its next answer is owed, that it
	// waits no longer and when it changed - and with release frees its lock as
	// well. It writes only while
	// the ticket still waits in the state it was found in, for a moment that
	// has come by now, and with release only while it is still locked: somebody
	// may have changed it since it was found, and then their change stands and
	// nothing is written. It answers whether it wrote.
	EndWait(ctx context.Context, ticket *model.Ticket, from uint, release bool, now time.Time,
		history []model.HistoryEntry) (bool, error)

	// Remind records that a ticket was reminded of now, provided it still waits
	// for the moment pendingUntil and was last reminded at reminded - nil for
	// never: a wait changed, ended or reminded of since it was found stays as it
	// is. It answers whether it recorded it.
	Remind(ctx context.Context, id uint, pendingUntil time.Time, reminded *time.Time, now time.Time) (bool, error)

	// OwedTickets are the tickets under a service level, not finished, with a
	// promise still to keep: a first answer not yet given, a next answer owed,
	// or a solution.
	OwedTickets(ctx context.Context) ([]*model.Ticket, error)

	// Escalate records told as what the agents around ticket were told of its
	// service level, provided the record is still the one ticket was read with:
	// one written meanwhile stays as it is. It answers whether it recorded it.
	Escalate(ctx context.Context, ticket *model.Ticket, told map[model.TicketEvent]time.Time) (bool, error)

	// FreeLock frees, as of now, the lock of a ticket locked no later than
	// lockedBy, provided it is still locked so and in one of the states named: a
	// lock taken again or answered under since it was found, or a ticket put to
	// wait, stays as it is. It answers whether it freed it.
	FreeLock(ctx context.Context, id uint, lockedBy time.Time, working []uint, now time.Time,
		history []model.HistoryEntry) (bool, error)

	// SetWatching records whether the account watches the ticket; watching twice
	// is watching once.
	SetWatching(ctx context.Context, ticketID, userID uint, watching bool) error

	// WatchedOf are those of the tickets that the account watches.
	WatchedOf(ctx context.Context, userID uint, ticketIDs []uint) ([]uint, error)

	// Watchers are the accounts that watch the ticket.
	Watchers(ctx context.Context, ticketID uint) ([]uint, error)

	// UnreadArticles are the articles of a ticket the reader has yet to read, as
	// model.Reader.Misses says, the oldest first.
	UnreadArticles(ctx context.Context, reader model.Reader, ticketID uint) ([]uint, error)

	// CountUnread is how many articles the reader has yet to read in each of the
	// tickets, for the tickets that hold any.
	CountUnread(ctx context.Context, reader model.Reader, ticketIDs []uint) (map[uint]uint, error)

	// NotSent are the articles that were not sent which the reader is told of, the
	// latest first and at most limit of them: those they wrote and those in the
	// tickets they own, in the queues given, that they have yet to read.
	NotSent(ctx context.Context, reader model.Reader, queueIDs []uint, limit int) ([]model.UnsentArticle, error)

	// MarkRead records that the account opened the articles at the moment given.
	// One it had opened before keeps the moment it was opened first, and one
	// that is gone is passed over.
	MarkRead(ctx context.Context, userID uint, articleIDs []uint, at time.Time) error
}

// Follower is a contact as the portal shows them tickets: those for them, and
// those for any of the organisations OrganisationIDs names.
type Follower struct {
	ContactID       uint
	OrganisationIDs []uint
}

// TicketFilter says which tickets a listing allows, and which page of them.
type TicketFilter struct {
	// QueueIDs are the queues the caller reaches. No queue is no ticket: the
	// filter never widens to "every queue" by being left empty.
	QueueIDs []uint

	// StateIDs narrows the listing to tickets in these states, when given.
	StateIDs []uint

	// OwnerID narrows it to one agent's tickets, when given.
	OwnerID *uint

	// WithoutOwner narrows it to the tickets nobody owns, and
	// WithoutResponsible to those nobody is responsible for.
	WithoutOwner       bool
	WithoutResponsible bool

	// ContactIDs and OrganisationIDs narrow it to the tickets for these customers,
	// when given.
	ContactIDs      []uint
	OrganisationIDs []uint

	// Follower narrows it to the tickets a contact follows in the portal, when
	// given.
	Follower *Follower

	// Search narrows it to tickets whose title or number holds the words.
	Search string

	// PriorityIDs and TypeIDs narrow it to tickets of these priorities and of
	// these types, when given.
	PriorityIDs []uint
	TypeIDs     []uint

	// ResponsibleID narrows it to the tickets one agent is responsible for, and
	// WatcherID to the tickets one agent watches, when given.
	ResponsibleID *uint
	WatcherID     *uint

	// UnreadBy narrows it to the tickets that hold an article the reader has yet
	// to read, when given.
	UnreadBy *model.Reader

	// HeldBy narrows it to the tickets one of these accounts owns or is
	// responsible for, when given; an empty list takes no ticket.
	HeldBy *[]uint

	// Locked narrows it to locked or to free tickets, when given.
	Locked *bool

	// ServiceLevelID narrows it to the tickets owed what one service level
	// promises, when given.
	ServiceLevelID *uint

	// Created, Changed and Closed narrow it to the tickets opened, last changed
	// and finished in a span, when given.
	Created *Span
	Changed *Span
	Closed  *Span

	// Text narrows it to the tickets that say every one of its words, when
	// given.
	Text *TicketText

	// OverdueAt narrows it to the tickets a promise has run out on unkept at that
	// moment, as model.Ticket.Escalated judges one, when given.
	OverdueAt *time.Time

	// Sort orders the listing. Its zero value puts the ticket changed last
	// first.
	Sort TicketSort

	// Limit and Page choose the page: Limit tickets, the first page being 1.
	Limit int
	Page  int
}

// TicketMoment names a moment every ticket may have, for counting tickets by
// the day it fell on.
type TicketMoment string

// The moments tickets are counted by: when each was opened, and when it was
// finished - which a ticket not finished has none of.
const (
	MomentOpened TicketMoment = "opened"
	MomentClosed TicketMoment = "closed"
)

// Span is the moments from From up to, and not including, Before; either end
// may be open.
type Span struct {
	From   *time.Time
	Before *time.Time
}

// TicketText is a search of what tickets say. Each of Words is found, case
// aside, in the ticket's title or number or in the subject, the text or the
// addresses of one of its articles - not necessarily all in the same one. An
// asterisk in a word stands for whatever is said there; every other sign is
// looked for as it is.
//
// CustomerArticlesOnly keeps the search to what a customer is shown: the
// subject and the text of the articles shown to customers. Whoever is shown only
// those must be searched only in those, or a word from an internal note, and a
// colleague a message went to in copy, would put a ticket among their results
// and so say what the note says and who read along.
type TicketText struct {
	Words                []string
	CustomerArticlesOnly bool
}

// TicketSort orders a listing of tickets; the zero value is the ticket changed
// last first. Ascending runs from the earliest moment, the lowest number, the
// first letter, the free tickets or the least urgent one, and its absence the
// other way.
type TicketSort struct {
	By        TicketSortKey
	Ascending bool

	// Order are the ids of every state, type or queue in the order what is
	// written for them reads, for a listing ordered by one of these. A state's
	// word is the reader's language's, so the tickets cannot be ordered by it
	// where they are kept.
	Order []uint
}

// TicketSortKey is what a listing of tickets is ordered by.
type TicketSortKey string

// What a listing of tickets can be ordered by. A priority is ordered by its
// level - the most urgent first unless ascending, level 1 being the most
// urgent - a state, a type and a queue by TicketSort.Order, and a person, a
// contact and an organisation by the name shown for them. A ticket that names
// none, waits for nothing or is not finished comes last whichever way the rest
// runs.
//
// No page shuffles between two reads: a tie in when a ticket was changed or
// opened is broken by its id in the same direction, one in anything else by the
// ticket changed last first - but of two tickets equally urgent the one opened
// first comes first whichever way the levels run, because it has waited longer.
const (
	SortByChanged      TicketSortKey = ""
	SortByCreated      TicketSortKey = "created"
	SortByPriority     TicketSortKey = "priority"
	SortByNumber       TicketSortKey = "number"
	SortByTitle        TicketSortKey = "title"
	SortByState        TicketSortKey = "state"
	SortByType         TicketSortKey = "type"
	SortByQueue        TicketSortKey = "queue"
	SortByLocked       TicketSortKey = "locked"
	SortByOwner        TicketSortKey = "owner"
	SortByResponsible  TicketSortKey = "responsible"
	SortByContact      TicketSortKey = "contact"
	SortByOrganisation TicketSortKey = "organisation"
	SortByClosed       TicketSortKey = "closed"
	SortByPending      TicketSortKey = "pending"
)

// TicketSortKeys are what a listing can be ordered by.
func TicketSortKeys() []TicketSortKey {
	return []TicketSortKey{
		SortByChanged, SortByCreated, SortByPriority, SortByNumber, SortByTitle, SortByState, SortByType, SortByQueue,
		SortByLocked, SortByOwner, SortByResponsible, SortByContact, SortByOrganisation, SortByClosed, SortByPending,
	}
}
