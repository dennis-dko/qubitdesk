package model

// Queue is where tickets are sorted to - a team's inbox - and
// what it decides for the tickets in it.
type Queue struct {
	ID   uint
	Name string

	// ParentID puts the queue under another, for finding it in a tree. The tree
	// decides nothing else: a queue's access is its own, not its parent's, so
	// moving a queue never widens who reaches it.
	ParentID *uint

	Description string
	Icon        Icon
	FollowUp    FollowUp

	// FollowUpLock locks a finished ticket for its owner again where a
	// customer's answer opens it, so that whoever knows the case goes on with
	// it. It asks nothing where FollowUp opens no finished ticket.
	FollowUpLock bool

	// UnlockMinutes is how long a ticket may stay locked to its owner before it
	// is free for somebody else, counted from the lock or from the last answer
	// the customer was given under it; zero never frees it.
	UnlockMinutes int

	// ServiceLevelID is the service level a ticket opened in the queue starts
	// with, where it names one.
	ServiceLevelID *uint

	// Portal says whether customers open tickets in the queue from the portal:
	// a team's inbox is not every team's door to the customers.
	Portal bool

	// SystemAddressID is the system address answers from the queue go out
	// from, under its name; nil sends from the outgoing server's own address.
	// Where a message written to an address lands is the address's to say, not
	// the queue's, so that several queues can answer from one address.
	SystemAddressID *uint

	// Signature is what an answer by mail from the queue is signed with, its
	// placeholders filled for the ticket, the agent writing and the queue;
	// empty signs nothing. SignatureHTML is the same as somebody formatted it,
	// in the markup richtext writes: empty where words are all there is to it,
	// as AutoReplyHTML and FollowUpRejectionHTML are beside theirs.
	Signature     string
	SignatureHTML string

	// AutoReply is what a customer is answered with when their message by mail
	// opens a ticket in the queue - a receipt naming the ticket's number, its
	// placeholders filled for the ticket and the queue. Empty answers nothing.
	AutoReply     string
	AutoReplyHTML string

	// FollowUpRejection is what the sender of an answer by mail to a finished
	// ticket is told where the queue takes no answer to it, its placeholders
	// filled for the ticket and the queue. Empty tells nothing, and the answer
	// is left for somebody to look at.
	FollowUpRejection     string
	FollowUpRejectionHTML string

	// Valid says whether a ticket may still be put into the queue. One that is
	// not keeps the tickets already in it.
	Valid bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool

	// Access is which roles reach the queue and how far. A role with no entry
	// does not reach it at all.
	Access []QueueAccess
}

// QueueAccess is how far one role reaches into a queue.
type QueueAccess struct {
	RoleID uint
	Level  AccessLevel
}

// AccessLevel is how far a role reaches into a queue: to read its tickets, or to
// work in it - create tickets there and change them - which includes reading.
type AccessLevel string

const (
	// AccessRead reaches a queue's tickets to read them.
	AccessRead AccessLevel = "read"

	// AccessWrite reaches a queue's tickets to create, change and read them.
	AccessWrite AccessLevel = "write"
)

// AccessLevels lists the levels a role can be given on a queue.
func AccessLevels() []AccessLevel {
	return []AccessLevel{AccessRead, AccessWrite}
}

// FollowUp is what an answer to a closed ticket in the queue does.
type FollowUp string

const (
	// FollowUpReopen opens the ticket again, which is what somebody answering
	// expects.
	FollowUpReopen FollowUp = "reopen"

	// FollowUpReject refuses the answer and tells its sender so.
	FollowUpReject FollowUp = "reject"

	// FollowUpNewTicket opens a new ticket for the answer and leaves the closed
	// one as it is.
	FollowUpNewTicket FollowUp = "new-ticket"
)

// FollowUps lists what an answer to a closed ticket can do.
func FollowUps() []FollowUp {
	return []FollowUp{FollowUpReopen, FollowUpReject, FollowUpNewTicket}
}

// MaxUnlockMinutes bounds a queue's unlock time. Chosen rather than derived: a
// week is longer than anybody leaves a ticket locked on purpose, and nothing good
// comes of a number large enough to mean never - which zero already says.
const MaxUnlockMinutes = 7 * 24 * 60
