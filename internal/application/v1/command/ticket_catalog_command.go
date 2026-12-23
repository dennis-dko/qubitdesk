package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// TicketStateCommand creates a ticket state or changes one. Creating needs Name
// and Type; changing leaves a nil field as it was.
type TicketStateCommand struct {
	Name        *string
	Type        *string
	Description *string
	// Icon is what the state is drawn with; the zero icon takes it away.
	Icon  *model.Icon
	Valid *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity

	// NextStateID is the state a waiting state moves a ticket on to, which a
	// state of the pending-auto type needs and no other may have.
	NextStateID *uint
}

// TicketPriorityCommand creates a ticket priority or changes one. Creating needs
// Name and Level; changing leaves a nil field as it was.
type TicketPriorityCommand struct {
	Name        *string
	Level       *int
	Description *string
	// Icon is what the priority is drawn with, as a state's is.
	Icon  *model.Icon
	Valid *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}

// TicketTypeCommand creates a ticket type or changes one. Creating needs Name;
// changing leaves a nil field as it was.
type TicketTypeCommand struct {
	Name        *string
	Description *string
	// Icon is what the type is drawn with, as a state's is.
	Icon  *model.Icon
	Valid *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}
