package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// JobCommand creates or changes a job. On a change an absent field stays as it
// was; Filter, MacroIDs and PlanIDs, where sent, take the place of what the
// job had, because each is one whole whose order or whole is the point.
type JobCommand struct {
	Name        *string
	Description *string
	Valid       *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
	Filter   *TicketFilterCommand
	MacroIDs *[]uint
	PlanIDs  *[]uint
}
