package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// MailFilterCommand creates a mail filter or changes one. Creating needs Name
// and Conditions; changing leaves a nil field as it was. Conditions and Set are
// each written whole where given, because a condition or a choice is only
// what it is beside the others.
type MailFilterCommand struct {
	Name    *string
	Comment *string
	Valid   *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity       *model.Validity
	StopAfterMatch *bool
	Conditions     *[]MailConditionCommand
	Set            *MailFilterSetCommand
}

// MailConditionCommand is one condition of a mail filter: a header, what is
// looked for in it, whether that is an address compared exactly, and whether
// the condition holds where it is not found.
type MailConditionCommand struct {
	Header  string
	Pattern string
	Address bool
	Negate  bool
}

// MailFilterSetCommand is what a mail filter gives a message, a nil field
// giving nothing.
type MailFilterSetCommand struct {
	Ignore         bool
	QueueID        *uint
	StateID        *uint
	PendingMinutes int
	PriorityID     *uint
	TypeID         *uint
	OwnerID        *uint
	ResponsibleID  *uint
	ContactID      *uint
	OrganisationID *uint
	ServiceLevelID *uint
}
