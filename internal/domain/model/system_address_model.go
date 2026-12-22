package model

// SystemAddress is one of the installation's own mail addresses: what answers
// from a queue go out from, under the name a customer sees beside it, and
// where a message written to it opens a ticket. A queue names the address it
// sends from (Queue.SystemAddressID), and the address names the queue it takes
// mail into, so that several queues can answer from one address while its mail
// still has one home. A retired address is not newly chosen, stays where a
// queue already sends from it, and takes no more mail into its queue - a
// message to it lands in its mailbox's queue, as one to an address nobody set
// up does.
type SystemAddress struct {
	ID uint

	// Address is kept in lower case, as an address is compared everywhere it is
	// read, and is no other system address's.
	Address string

	// DisplayName is the name a customer sees beside the address; empty sends
	// the address alone.
	DisplayName string

	// QueueID is where a message written to the address opens a ticket; nil
	// leaves it to the mailbox that fetched it.
	QueueID *uint

	Comment string
	Valid   bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
}

// Sender is the address as a message's From is written with it.
func (a SystemAddress) Sender() MailAddress {
	return MailAddress{Name: a.DisplayName, Address: a.Address}
}

// MaxSystemAddressCommentLength bounds an address's comment, kept in a
// VARCHAR(2000) as a queue's description is.
const MaxSystemAddressCommentLength = 2000
