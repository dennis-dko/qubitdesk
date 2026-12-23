package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// QueueCommand creates a queue or changes one. Creating needs Name; changing
// leaves a nil field as it was.
//
// The parent is the one field that has to be emptiable, so its third state is
// said out loud: ClearParent moves the queue to the top, and a nil ParentID
// means only that the request said nothing about it.
type QueueCommand struct {
	Name        *string
	ParentID    *uint
	ClearParent bool
	Description *string
	// Icon is what the queue is drawn with; the zero icon takes it away.
	Icon          *model.Icon
	FollowUp      *string
	FollowUpLock  *bool
	UnlockMinutes *int
	Valid         *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
	Portal   *bool

	// SystemAddressID names the system address answers from the queue go out
	// from; ClearSystemAddress takes it off, sending from the outgoing server's
	// own address, for the reason ClearParent is said.
	SystemAddressID    *uint
	ClearSystemAddress bool

	// Signature is left as it is where nil, in its words and as it is formatted;
	// an empty one signs nothing.
	Signature     *string
	SignatureHTML *string

	// AutoReply is left as it is where nil, as the signature is; an empty one
	// answers nothing.
	AutoReply     *string
	AutoReplyHTML *string

	// FollowUpRejection is left as it is where nil, as the signature is; an
	// empty one tells nothing.
	FollowUpRejection     *string
	FollowUpRejectionHTML *string

	// ServiceLevelID names the service level a new ticket in the queue starts
	// with; ClearServiceLevel takes it off, for the reason ClearParent is said.
	ServiceLevelID    *uint
	ClearServiceLevel bool

	// Access replaces the roles that reach the queue when it is not nil; an empty
	// list leaves the queue to whoever holds queues:write.
	Access *[]QueueAccessCommand
}

// QueueAccessCommand gives one role a level of access to a queue.
type QueueAccessCommand struct {
	RoleID uint
	Level  string
}
